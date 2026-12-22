package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/apache/rocketmq-client-go/v2/admin"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
	"github.com/google/uuid"
)

type RocketMQNativeClient interface {
	Ping(context.Context) error
	ListTopics(context.Context) ([]string, error)
	DescribeTopic(context.Context, string) (NativeResourceDetails, error)
	Close() error
}

type RocketMQNativeClientFactory interface {
	New(context.Context, NativeDatabaseConfig) (RocketMQNativeClient, error)
}

type RocketMQNativeProvider struct{ factory RocketMQNativeClientFactory }

func NewRocketMQNativeProvider(factory RocketMQNativeClientFactory) *RocketMQNativeProvider {
	return &RocketMQNativeProvider{factory: factory}
}

func NewDefaultRocketMQNativeProvider() *RocketMQNativeProvider {
	return NewRocketMQNativeProvider(rocketMQDefaultFactory{})
}

func (p *RocketMQNativeProvider) Test(ctx context.Context, cfg NativeDatabaseConfig) error {
	client, err := p.factory.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer client.Close()
	return client.Ping(ctx)
}

func (p *RocketMQNativeProvider) Connect(ctx context.Context, cfg NativeDatabaseConfig) (NativeDatabaseClient, error) {
	client, err := p.factory.New(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &rocketMQNativeSession{client: client, messageOperations: newMessageOperations(NativeDatabaseTypeRocketMQ, client)}, nil
}

type rocketMQNativeSession struct {
	messageOperations
	client RocketMQNativeClient
}

func (s *rocketMQNativeSession) ListPrimaryResources(ctx context.Context) ([]NativeResource, error) {
	topics, err := s.client.ListTopics(ctx)
	if err != nil {
		return nil, err
	}
	sort.Strings(topics)
	resources := make([]NativeResource, 0, len(topics))
	for _, topic := range topics {
		resources = append(resources, NativeResource{Kind: NativeResourceKindCollection, Name: topic})
	}
	return resources, nil
}

func (*rocketMQNativeSession) ListSecondaryResources(context.Context, string) ([]NativeResource, error) {
	return []NativeResource{}, nil
}

func (s *rocketMQNativeSession) Close() error { return s.client.Close() }

func (s *rocketMQNativeSession) DescribeResource(ctx context.Context, _ string, name string) (NativeResourceDetails, error) {
	return s.client.DescribeTopic(ctx, name)
}

type rocketMQDefaultFactory struct{}

func (rocketMQDefaultFactory) New(_ context.Context, cfg NativeDatabaseConfig) (RocketMQNativeClient, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port == 0 {
		port = 9876
	}
	addr := host + ":" + strconv.Itoa(port)
	opts := []admin.AdminOption{
		admin.WithResolver(primitive.NewPassthroughResolver([]string{addr})),
	}
	user := strings.TrimSpace(cfg.User)
	password := strings.TrimSpace(cfg.Password)
	if user != "" || password != "" {
		opts = append(opts, admin.WithCredentials(primitive.Credentials{
			AccessKey: user,
			SecretKey: password,
		}))
	}
	adm, err := admin.NewAdmin(opts...)
	if err != nil {
		return nil, fmt.Errorf("创建 RocketMQ Admin 失败: %w", err)
	}
	return &rocketMQAdminClient{
		admin: adm, nameserver: addr,
		credentials: primitive.Credentials{AccessKey: user, SecretKey: password},
		debugGroup:  "sshTools_debug_" + uuid.NewString(),
	}, nil
}

type rocketMQAdminClient struct {
	admin       admin.Admin
	nameserver  string
	credentials primitive.Credentials
	debugGroup  string
}

func (c *rocketMQAdminClient) Ping(ctx context.Context) error {
	_, err := c.admin.FetchAllTopicList(ctx)
	if err != nil {
		return fmt.Errorf("连接 RocketMQ NameServer 失败: %w", err)
	}
	return nil
}

func (c *rocketMQAdminClient) ListTopics(ctx context.Context) ([]string, error) {
	result, err := c.admin.FetchAllTopicList(ctx)
	if err != nil {
		return nil, fmt.Errorf("列出 RocketMQ Topic 失败: %w", err)
	}
	topics := make([]string, 0, len(result.TopicList))
	for _, topic := range result.TopicList {
		name := strings.TrimSpace(topic)
		if name == "" || strings.HasPrefix(name, "%") || strings.HasPrefix(name, "RMQ_SYS_") {
			continue
		}
		topics = append(topics, name)
	}
	return topics, nil
}

func (c *rocketMQAdminClient) DescribeTopic(ctx context.Context, name string) (NativeResourceDetails, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return NativeResourceDetails{}, fmt.Errorf("RocketMQ Topic 名称不能为空")
	}
	queues, err := c.admin.FetchPublishMessageQueues(ctx, name)
	if err != nil {
		content, marshalErr := json.Marshal(map[string]any{
			"topic":      name,
			"nameserver": c.nameserver,
			"error":      err.Error(),
		})
		if marshalErr != nil {
			return NativeResourceDetails{}, marshalErr
		}
		return NativeResourceDetails{
			Kind:    NativeResourceKindCollection,
			Name:    name,
			Summary: "Topic 存在，但读取队列路由失败",
			Content: string(content),
		}, nil
	}
	queuePayload := make([]map[string]any, 0, len(queues))
	for _, queue := range queues {
		if queue == nil {
			continue
		}
		queuePayload = append(queuePayload, map[string]any{
			"topic":      queue.Topic,
			"brokerName": queue.BrokerName,
			"queueId":    queue.QueueId,
		})
	}
	content, err := json.Marshal(map[string]any{
		"topic":      name,
		"nameserver": c.nameserver,
		"queues":     queuePayload,
	})
	if err != nil {
		return NativeResourceDetails{}, err
	}
	return NativeResourceDetails{
		Kind:    NativeResourceKindCollection,
		Name:    name,
		Summary: fmt.Sprintf("%d 个写队列", len(queuePayload)),
		Content: string(content),
	}, nil
}

func (c *rocketMQAdminClient) Close() error {
	if c.admin == nil {
		return nil
	}
	return c.admin.Close()
}

func (c *rocketMQAdminClient) queue(ctx context.Context, name string, route messageRoute) (*primitive.MessageQueue, error) {
	queues, err := c.admin.FetchPublishMessageQueues(ctx, name)
	if err != nil {
		return nil, err
	}
	for _, q := range queues {
		if q != nil && q.BrokerName == route.Broker && q.QueueId == int(*route.Partition) {
			return &primitive.MessageQueue{Topic: name, BrokerName: q.BrokerName, QueueId: q.QueueId}, nil
		}
	}
	return nil, fmt.Errorf("队列路由已改变，请刷新 Topic")
}

func (c *rocketMQAdminClient) sendMessage(ctx context.Context, name string, msg messageWrite) (string, error) {
	queue, err := c.queue(ctx, name, msg.messageRoute)
	if err != nil {
		return "", err
	}
	p, err := producer.NewDefaultProducer(
		producer.WithInstanceName(uuid.NewString()), producer.WithGroupName("sshTools_debug_producer"),
		producer.WithNsResolver(primitive.NewPassthroughResolver([]string{c.nameserver})),
		producer.WithCredentials(c.credentials), producer.WithRetry(0), producer.WithQueueSelector(producer.NewManualQueueSelector()))
	if err != nil {
		return "", err
	}
	if err = p.Start(); err != nil {
		return "", err
	}
	defer p.Shutdown()
	record := primitive.NewMessage(name, []byte(msg.Value))
	record.Queue = queue
	if msg.Key != "" {
		record.WithKeys([]string{msg.Key})
	}
	if msg.Tag != "" {
		record.WithTag(msg.Tag)
	}
	result, err := p.SendSync(ctx, record)
	if err != nil {
		return "", err
	}
	if result.Status != primitive.SendOK {
		return "", fmt.Errorf("RocketMQ 返回状态 %d，请核对投递结果", result.Status)
	}
	return fmt.Sprintf("%s / %d · Offset %d · %s", queue.BrokerName, queue.QueueId, result.QueueOffset, result.MsgID), nil
}

func (c *rocketMQAdminClient) readMessages(ctx context.Context, name string, q messageRead) ([]messageRecord, error) {
	queue, err := c.queue(ctx, name, q.messageRoute)
	if err != nil {
		return nil, err
	}
	// 只用 PullFrom，禁止后台分配队列和自动提交。
	reader, err := consumer.NewPullConsumer(consumer.WithGroupName(c.debugGroup), consumer.WithInstance(uuid.NewString()),
		consumer.WithNsResolver(primitive.NewPassthroughResolver([]string{c.nameserver})),
		consumer.WithCredentials(c.credentials), consumer.WithAutoCommit(false),
		consumer.WithStrategy(func(string, string, []*primitive.MessageQueue, []string) []*primitive.MessageQueue { return nil }))
	if err != nil {
		return nil, err
	}
	if err = reader.Subscribe(name, consumer.MessageSelector{}); err != nil {
		return nil, err
	}
	if err = reader.Start(); err != nil {
		return nil, err
	}
	defer reader.Shutdown()
	return pullRocketMessages(ctx, reader, queue, q)
}

type rocketPuller interface {
	PullFrom(context.Context, *primitive.MessageQueue, int64, int) (*primitive.PullResult, error)
}

func pullRocketMessages(ctx context.Context, reader rocketPuller, queue *primitive.MessageQueue, q messageRead) ([]messageRecord, error) {
	var offset int64
	if q.Start == "offset" {
		offset, _ = strconv.ParseInt(q.Offset, 10, 64)
	}
	// 从响应中的保留范围确定首尾位置，避免把过期位点当成空队列。
	count := q.Limit
	if q.Start == "latest" {
		count = 1
	}
	result, err := reader.PullFrom(ctx, queue, offset, count)
	if err != nil {
		return nil, err
	}
	if q.Start != "offset" && result.MaxOffset > result.MinOffset {
		target := result.MinOffset
		if q.Start == "latest" {
			target = max(target, result.MaxOffset-int64(q.Limit))
		}
		if target != offset || count != q.Limit {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			result, err = reader.PullFrom(ctx, queue, target, q.Limit)
			if err != nil {
				return nil, err
			}
		}
	}
	switch result.Status {
	case primitive.PullNoNewMsg, primitive.PullNoMsgMatched:
		return nil, nil
	case primitive.PullOffsetIllegal:
		return nil, fmt.Errorf("位点不在可读范围 [%d, %d)", result.MinOffset, result.MaxOffset)
	case primitive.PullFound:
	default:
		return nil, fmt.Errorf("RocketMQ 拉取失败，状态 %d", result.Status)
	}
	rows := make([]messageRecord, 0, q.Limit)
	for _, msg := range result.GetMessageExts() {
		row := previewMessage(msg.Body)
		row.ID = msg.MsgId
		row.Key = msg.GetKeys()
		row.Tag = msg.GetTags()
		row.Time = msg.StoreTimestamp
		row.Offset = strconv.FormatInt(msg.QueueOffset, 10)
		rows = append(rows, row)
	}
	return rows, nil
}
