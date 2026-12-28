package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQNativeClient interface {
	Ping(context.Context) error
	ListQueues(context.Context) ([]string, error)
	DescribeQueue(context.Context, string) (NativeResourceDetails, error)
	Close() error
}

type RabbitMQNativeClientFactory interface {
	New(context.Context, NativeDatabaseConfig) (RabbitMQNativeClient, error)
}

type RabbitMQNativeProvider struct{ factory RabbitMQNativeClientFactory }

func NewRabbitMQNativeProvider(factory RabbitMQNativeClientFactory) *RabbitMQNativeProvider {
	return &RabbitMQNativeProvider{factory: factory}
}

func NewDefaultRabbitMQNativeProvider() *RabbitMQNativeProvider {
	return NewRabbitMQNativeProvider(rabbitMQDefaultFactory{})
}

func (p *RabbitMQNativeProvider) Test(ctx context.Context, cfg NativeDatabaseConfig) error {
	client, err := p.factory.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer client.Close()
	return client.Ping(ctx)
}

func (p *RabbitMQNativeProvider) Connect(ctx context.Context, cfg NativeDatabaseConfig) (NativeDatabaseClient, error) {
	client, err := p.factory.New(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &rabbitMQNativeSession{client: client, messageOperations: newMessageOperations(NativeDatabaseTypeRabbitMQ, client)}, nil
}

type rabbitMQNativeSession struct {
	messageOperations
	client RabbitMQNativeClient
}

func (s *rabbitMQNativeSession) ListPrimaryResources(ctx context.Context) ([]NativeResource, error) {
	queues, err := s.client.ListQueues(ctx)
	if err != nil {
		return nil, err
	}
	sort.Strings(queues)
	resources := make([]NativeResource, 0, len(queues))
	for _, name := range queues {
		resources = append(resources, NativeResource{Kind: NativeResourceKindCollection, Name: name})
	}
	return resources, nil
}

func (*rabbitMQNativeSession) ListSecondaryResources(context.Context, string) ([]NativeResource, error) {
	return []NativeResource{}, nil
}

func (s *rabbitMQNativeSession) Close() error { return s.client.Close() }

// DescribeSession 仅从当前虚拟主机的管理接口读取队列指标，不消费任何消息。
func (s *rabbitMQNativeSession) DescribeSession(ctx context.Context) (NativeResourceDetails, error) {
	client, ok := s.client.(interface {
		fetchQueues(context.Context) ([]rabbitMQQueueInfo, error)
	})
	if !ok {
		return NativeResourceDetails{}, ErrNativeOperationUnsupported
	}
	rows, err := client.fetchQueues(ctx)
	if err != nil {
		return NativeResourceDetails{}, err
	}
	data, err := json.Marshal(rows)
	return NativeResourceDetails{Kind: NativeResourceKindCollection, Summary: fmt.Sprintf("%d 个队列", len(rows)), Content: string(data)}, err
}

func (s *rabbitMQNativeSession) DescribeResource(ctx context.Context, _ string, name string) (NativeResourceDetails, error) {
	return s.client.DescribeQueue(ctx, name)
}

type rabbitMQDefaultFactory struct{}

func (rabbitMQDefaultFactory) New(_ context.Context, cfg NativeDatabaseConfig) (RabbitMQNativeClient, error) {
	host, amqpPort, mgmtPort := rabbitMQEndpoints(cfg)
	user := strings.TrimSpace(cfg.User)
	password := cfg.Password
	if user == "" {
		user = "guest"
	}
	if password == "" {
		password = "guest"
	}
	vhost := strings.TrimSpace(cfg.Database)
	if vhost == "" {
		vhost = "/"
	}
	return &rabbitMQClient{
		host:     host,
		amqpPort: amqpPort,
		mgmtPort: mgmtPort,
		user:     user,
		password: password,
		vhost:    vhost,
		timeout:  rabbitMQTimeout(cfg),
	}, nil
}

func rabbitMQEndpoints(cfg NativeDatabaseConfig) (host string, amqpPort, mgmtPort int) {
	host = strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	amqpPort = cfg.Port
	if amqpPort == 0 {
		amqpPort = 5672
	}
	mgmtPort = 15672
	if amqpPort == 15672 {
		amqpPort = 5672
		mgmtPort = 15672
	}
	return host, amqpPort, mgmtPort
}

func rabbitMQTimeout(cfg NativeDatabaseConfig) time.Duration {
	if cfg.Timeout > 0 {
		return cfg.Timeout
	}
	return 8 * time.Second
}

type rabbitMQClient struct {
	host     string
	amqpPort int
	mgmtPort int
	user     string
	password string
	vhost    string
	timeout  time.Duration
	conn     *amqp.Connection
}

func (c *rabbitMQClient) amqpURL() string {
	auth := url.UserPassword(c.user, c.password).String()
	if c.vhost == "" || c.vhost == "/" {
		return fmt.Sprintf("amqp://%s@%s:%d/", auth, c.host, c.amqpPort)
	}
	return fmt.Sprintf("amqp://%s@%s:%d/%s", auth, c.host, c.amqpPort, url.PathEscape(c.vhost))
}

func (c *rabbitMQClient) Ping(ctx context.Context) error {
	_ = ctx
	conn, err := amqp.DialConfig(c.amqpURL(), amqp.Config{Dial: amqp.DefaultDial(c.timeout)})
	if err != nil {
		return fmt.Errorf("连接 RabbitMQ AMQP 失败: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("打开 RabbitMQ Channel 失败: %w", err)
	}
	_ = ch.Close()
	c.conn = conn
	return nil
}

func (c *rabbitMQClient) ListQueues(ctx context.Context) ([]string, error) {
	queues, err := c.fetchQueues(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(queues))
	for _, item := range queues {
		if item.Name != "" {
			names = append(names, item.Name)
		}
	}
	return names, nil
}

func (c *rabbitMQClient) DescribeQueue(ctx context.Context, name string) (NativeResourceDetails, error) {
	if name == "" {
		return NativeResourceDetails{}, fmt.Errorf("RabbitMQ Queue 名称不能为空")
	}
	queues, err := c.fetchQueues(ctx)
	if err != nil {
		return NativeResourceDetails{}, err
	}
	for _, item := range queues {
		if item.Name != name {
			continue
		}
		content, err := json.Marshal(map[string]any{
			"name":       item.Name,
			"vhost":      item.Vhost,
			"durable":    item.Durable,
			"autoDelete": item.AutoDelete,
			"messages":   item.Messages,
			"ready":      item.Ready,
			"unacked":    item.Unacked,
			"state":      item.State,
			"node":       item.Node,
			"queueType":  item.QueueType,
			"consumers":  item.Consumers,
		})
		if err != nil {
			return NativeResourceDetails{}, err
		}
		return NativeResourceDetails{
			Kind:    NativeResourceKindCollection,
			Name:    name,
			Summary: fmt.Sprintf("消息 %s · 消费者 %s", queueMetric(item.Messages), queueMetric(item.Consumers)),
			Content: string(content),
		}, nil
	}
	return NativeResourceDetails{}, fmt.Errorf("未找到 RabbitMQ Queue: %s", name)
}

func (c *rabbitMQClient) Close() error {
	if c.conn != nil {
		err := c.conn.Close()
		return err
	}
	return nil
}

func queueMetric[T int | int64](value *T) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprint(*value)
}

type rabbitMQQueueInfo struct {
	Name       string `json:"name"`
	Vhost      string `json:"vhost"`
	Durable    bool   `json:"durable"`
	AutoDelete bool   `json:"auto_delete"`
	Messages   *int64 `json:"messages"`
	Consumers  *int   `json:"consumers"`
	Ready      *int64 `json:"messages_ready"`
	Unacked    *int64 `json:"messages_unacknowledged"`
	State      string `json:"state"`
	Node       string `json:"node"`
	QueueType  string `json:"type"`
}

func (c *rabbitMQClient) fetchQueues(ctx context.Context) ([]rabbitMQQueueInfo, error) {
	endpoint := fmt.Sprintf(
		"http://%s:%d/api/queues/%s",
		c.host,
		c.mgmtPort,
		url.PathEscape(c.vhost),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.user, c.password)
	client := &http.Client{Timeout: c.timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("读取 RabbitMQ Management API 失败（默认端口 %d）: %w", c.mgmtPort, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("RabbitMQ Management API 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var queues []rabbitMQQueueInfo
	if err := json.Unmarshal(body, &queues); err != nil {
		return nil, fmt.Errorf("解析 RabbitMQ Queue 列表失败: %w", err)
	}
	return queues, nil
}

func (c *rabbitMQClient) sendMessage(ctx context.Context, name string, msg messageWrite) (string, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return "", err
	}
	defer ch.Close()
	if err = ch.Confirm(false); err != nil {
		return "", err
	}
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	headers := amqp.Table{}
	for key, value := range msg.Headers {
		headers[key] = value
	}
	contentType := "text/plain"
	if json.Valid([]byte(msg.Value)) {
		contentType = "application/json"
	}
	confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", name, true, false, amqp.Publishing{
		Headers: headers, MessageId: msg.Key, Body: []byte(msg.Value), Timestamp: time.Now(), ContentType: contentType,
	})
	if err != nil {
		return "", err
	}
	ack, err := confirm.WaitContext(ctx)
	if err != nil {
		return "", err
	}
	if !ack {
		return "", fmt.Errorf("RabbitMQ 未确认投递")
	}
	// 无法路由的 mandatory 消息会先返回再确认。
	select {
	case ret, ok := <-returned:
		if !ok {
			return "", fmt.Errorf("RabbitMQ 通道已关闭")
		}
		return "", fmt.Errorf("消息未路由到队列 %s: %s", name, ret.ReplyText)
	default:
		return "队列 " + name, nil
	}
}

type rabbitSampleChannel interface {
	Get(string, bool) (amqp.Delivery, bool, error)
	Nack(uint64, bool, bool) error
}

func (c *rabbitMQClient) readMessages(ctx context.Context, name string, q messageRead) ([]messageRecord, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return nil, err
	}
	defer ch.Close()
	return sampleRabbitMessages(ctx, ch, name, q.Limit)
}

func sampleRabbitMessages(ctx context.Context, ch rabbitSampleChannel, name string, limit int) (rows []messageRecord, err error) {
	// 单独通道暂存未确认的投递。整批取完再放回，避免在同一批反复读到第一条。
	var last uint64
	defer func() {
		if last != 0 {
			if nackErr := ch.Nack(last, true, true); nackErr != nil {
				err = fmt.Errorf("请求消息重新入队失败: %w", nackErr)
			}
		}
	}()
	for len(rows) < limit {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		msg, ok, err := ch.Get(name, false)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		last = msg.DeliveryTag
		row := previewMessage(msg.Body)
		row.ID = msg.MessageId
		row.Redelivered = msg.Redelivered
		row.Headers = msg.Headers
		if !msg.Timestamp.IsZero() {
			row.Time = msg.Timestamp.UnixMilli()
		}
		rows = append(rows, row)
		if msg.MessageCount == 0 {
			break
		}
	}
	return rows, nil
}
