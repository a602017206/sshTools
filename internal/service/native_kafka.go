package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

type KafkaNativeClient interface {
	Ping(context.Context) error
	ListTopics(context.Context) ([]string, error)
	DescribeTopic(context.Context, string) (NativeResourceDetails, error)
	Close() error
}
type KafkaNativeClientFactory interface {
	New(context.Context, NativeDatabaseConfig) (KafkaNativeClient, error)
}
type KafkaNativeProvider struct{ factory KafkaNativeClientFactory }

func NewKafkaNativeProvider(factory KafkaNativeClientFactory) *KafkaNativeProvider {
	return &KafkaNativeProvider{factory: factory}
}
func NewDefaultKafkaNativeProvider() *KafkaNativeProvider {
	return NewKafkaNativeProvider(kafkaFranzClientFactory{})
}
func (p *KafkaNativeProvider) Test(ctx context.Context, cfg NativeDatabaseConfig) error {
	client, err := p.factory.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer client.Close()
	return client.Ping(ctx)
}
func (p *KafkaNativeProvider) Connect(ctx context.Context, cfg NativeDatabaseConfig) (NativeDatabaseClient, error) {
	client, err := p.factory.New(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &kafkaNativeSession{client: client, messageOperations: newMessageOperations(NativeDatabaseTypeKafka, client)}, nil
}

type kafkaNativeSession struct {
	messageOperations
	client KafkaNativeClient
}

func (s *kafkaNativeSession) ListPrimaryResources(ctx context.Context) ([]NativeResource, error) {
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
func (*kafkaNativeSession) ListSecondaryResources(context.Context, string) ([]NativeResource, error) {
	return []NativeResource{}, nil
}
func (s *kafkaNativeSession) Close() error { return s.client.Close() }
func (s *kafkaNativeSession) DescribeResource(ctx context.Context, _ string, name string) (NativeResourceDetails, error) {
	return s.client.DescribeTopic(ctx, name)
}

type kafkaFranzClientFactory struct{}

func (kafkaFranzClientFactory) New(_ context.Context, cfg NativeDatabaseConfig) (KafkaNativeClient, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port == 0 {
		port = 9092
	}
	opts := []kgo.Opt{
		kgo.SeedBrokers(host + ":" + strconv.Itoa(port)),
		kgo.RecordPartitioner(kgo.ManualPartitioner()),
		kgo.RecordDeliveryTimeout(15 * time.Second),
	}
	user := strings.TrimSpace(cfg.User)
	if user != "" || cfg.Password != "" {
		if user == "" || cfg.Password == "" {
			return nil, fmt.Errorf("Kafka SCRAM-SHA-256 认证需要用户名和密码")
		}
		auth := scram.Auth{User: user, Pass: cfg.Password}
		opts = append(opts, kgo.SASL(auth.AsSha256Mechanism()))
	}
	client, err := kgo.NewClient(opts...)
	if err != nil {
		return nil, err
	}
	return &kafkaFranzClient{client: client}, nil
}

type kafkaFranzClient struct{ client *kgo.Client }

func (c *kafkaFranzClient) Ping(ctx context.Context) error { return c.client.Ping(ctx) }
func (c *kafkaFranzClient) ListTopics(ctx context.Context) ([]string, error) {
	response, err := c.client.Request(ctx, kmsg.NewPtrMetadataRequest())
	if err != nil {
		return nil, err
	}
	metadata := response.(*kmsg.MetadataResponse)
	topics := make([]string, 0, len(metadata.Topics))
	for _, topic := range metadata.Topics {
		if topic.ErrorCode == 0 && !topic.IsInternal && topic.Topic != nil {
			topics = append(topics, *topic.Topic)
		}
	}
	return topics, nil
}
func (c *kafkaFranzClient) DescribeTopic(ctx context.Context, name string) (NativeResourceDetails, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return NativeResourceDetails{}, fmt.Errorf("Kafka Topic 名称不能为空")
	}
	request := kmsg.NewPtrMetadataRequest()
	request.Topics = append(request.Topics, kmsg.MetadataRequestTopic{Topic: &name})
	response, err := c.client.Request(ctx, request)
	if err != nil {
		return NativeResourceDetails{}, err
	}
	metadata := response.(*kmsg.MetadataResponse)
	if len(metadata.Topics) != 1 {
		return NativeResourceDetails{}, fmt.Errorf("未找到 Kafka Topic: %s", name)
	}
	topic := metadata.Topics[0]
	if topic.ErrorCode != 0 {
		return NativeResourceDetails{}, fmt.Errorf("读取 Kafka Topic %s 失败: %s", name, kerr.ErrorForCode(topic.ErrorCode))
	}
	// Broker 返回的顺序不固定。让详情表和默认发送分区使用相同的数字顺序。
	sort.Slice(topic.Partitions, func(i, j int) bool {
		return topic.Partitions[i].Partition < topic.Partitions[j].Partition
	})
	partitions := make([]map[string]any, 0, len(topic.Partitions))
	for _, partition := range topic.Partitions {
		partitions = append(partitions, map[string]any{"id": partition.Partition, "leader": partition.Leader, "replicas": partition.Replicas, "isr": partition.ISR})
	}
	content, err := json.Marshal(map[string]any{"partitions": partitions})
	if err != nil {
		return NativeResourceDetails{}, err
	}
	return NativeResourceDetails{Kind: NativeResourceKindCollection, Name: name, Summary: fmt.Sprintf("%d 个分区", len(partitions)), Content: string(content)}, nil
}
func (c *kafkaFranzClient) Close() error { c.client.Close(); return nil }

func (c *kafkaFranzClient) sendMessage(ctx context.Context, name string, msg messageWrite) (string, error) {
	record := &kgo.Record{Topic: name, Partition: *msg.Partition, Value: []byte(msg.Value)}
	if msg.Key != "" {
		record.Key = []byte(msg.Key)
	}
	for key, value := range msg.Headers {
		record.Headers = append(record.Headers, kgo.RecordHeader{Key: key, Value: []byte(value)})
	}
	if err := c.client.ProduceSync(ctx, record).FirstErr(); err != nil {
		return "", err
	}
	return fmt.Sprintf("分区 %d · Offset %d", record.Partition, record.Offset), nil
}

func (c *kafkaFranzClient) readMessages(ctx context.Context, name string, q messageRead) ([]messageRecord, error) {
	offset := kgo.NewOffset().AtStart()
	switch q.Start {
	case "latest":
		offset = kgo.NewOffset().AtEnd().Relative(-int64(q.Limit))
	case "offset":
		n, _ := strconv.ParseInt(q.Offset, 10, 64)
		offset = kgo.NewOffset().At(n)
	}
	// 独立客户端直接分配分区，不加入消费组，也不影响其他调试请求的位点。
	opts := append([]kgo.Opt{}, c.client.Opts()...)
	reader, err := kgo.NewClient(append(opts,
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{name: {*q.Partition: offset}}),
		kgo.ConsumeResetOffset(kgo.NoResetOffset()), kgo.FetchIsolationLevel(kgo.ReadCommitted()),
		kgo.FetchMaxBytes(4<<20), kgo.FetchMaxPartitionBytes(4<<20), kgo.FetchMaxWait(300*time.Millisecond))...)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	poll, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(c.client.Context(), cancel)
	defer stop()
	fetches := reader.PollRecords(poll, q.Limit)
	if err := fetches.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, nil
		}
		return nil, err
	}
	rows := make([]messageRecord, 0, q.Limit)
	fetches.EachRecord(func(r *kgo.Record) {
		row := previewMessage(r.Value)
		row.Offset = strconv.FormatInt(r.Offset, 10)
		row.Time = r.Timestamp.UnixMilli()
		row.Key = string(r.Key)
		headers := make([][2]string, 0, len(r.Headers))
		for _, h := range r.Headers {
			headers = append(headers, [2]string{h.Key, string(h.Value)})
		}
		if len(headers) > 0 {
			row.Headers = headers
		}
		rows = append(rows, row)
	})
	return rows, nil
}
