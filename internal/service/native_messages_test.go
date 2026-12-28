package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/apache/rocketmq-client-go/v2/primitive"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/twmb/franz-go/pkg/kfake"
)

func TestKafkaMessageRoundTrip(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(2, "orders"))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	host, p, _ := net.SplitHostPort(cluster.ListenAddrs()[0])
	port, _ := strconv.Atoi(p)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	svc := NewNativeDatabaseService(map[NativeDatabaseType]NativeDatabaseProvider{NativeDatabaseTypeKafka: NewDefaultKafkaNativeProvider()})
	if err = svc.Connect(ctx, "test", NativeDatabaseConfig{Type: NativeDatabaseTypeKafka, Host: host, Port: port}); err != nil {
		t.Fatal(err)
	}
	defer svc.Close("test")
	for _, payload := range []string{
		`{"partition":0,"value":"different partition"}`,
		`{"partition":1,"value":"first"}`,
		`{"partition":1,"key":"order-id","headers":{"source":"manual"},"value":"second"}`,
	} {
		if _, err := svc.MutateResource(ctx, "test", "messages", "orders", "send_message", payload); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ request, want string }{
		{`{"partition":1,"limit":1,"start":"latest"}`, "second"},
		{`{"partition":1,"limit":10,"start":"earliest"}`, "first"},
		{`{"partition":1,"limit":1,"start":"offset","offset":"1"}`, "second"},
		{`{"partition":1,"limit":10,"start":"latest"}`, "first"},
	} {
		result, err := svc.ExecuteQuery(ctx, "test", "messages", "orders", test.request)
		if err != nil {
			t.Fatal(err)
		}
		var data struct {
			Messages []messageRecord `json:"messages"`
		}
		if json.Unmarshal([]byte(result.Content), &data) != nil || len(data.Messages) == 0 || data.Messages[0].Value != test.want {
			t.Fatalf("%s -> %s", test.request, result.Content)
		}
		if test.want == "second" && (data.Messages[0].Offset != "1" || data.Messages[0].Key != "order-id" || !strings.Contains(result.Content, "manual")) {
			t.Fatal(result.Content)
		}
	}
}

func TestMessageOperationBounds(t *testing.T) {
	ctx := context.Background()
	kafka := newMessageOperations(NativeDatabaseTypeKafka, &kafkaFranzClient{})
	for _, body := range []string{`{}`, `{"limit":0,"partition":0}`, `{"limit":51,"partition":0,"start":"latest"}`, `{"limit":10,"partition":0,"start":"offset","offset":"-1"}`, `{"limit":2,"start":"earliest"}`} {
		if _, err := kafka.ExecuteQuery(ctx, "messages", "a", body); err == nil {
			t.Fatal(body)
		}
	}
	for _, body := range []string{`{"partition":0,"value":""}`, `{"value":"x"}`, `{"partition":0,"value":"` + strings.Repeat("x", maxMessageBytes+1) + `"}`} {
		if _, err := kafka.MutateResource(ctx, "messages", "a", "send_message", body); err == nil {
			t.Fatal("invalid message accepted")
		}
	}
	rabbit := newMessageOperations(NativeDatabaseTypeRabbitMQ, &rabbitMQClient{})
	if _, err := rabbit.ExecuteQuery(ctx, "messages", "orders", `{"limit":1}`); err == nil {
		t.Fatal("missing requeue consent")
	}
	rocket := newMessageOperations(NativeDatabaseTypeRocketMQ, &rocketMQAdminClient{})
	if _, err := rocket.MutateResource(ctx, "messages", "orders", "send_message", `{"value":"test","partition":0}`); err == nil {
		t.Fatal("missing broker")
	}
	if !previewMessage([]byte{0xff}).Binary || !previewMessage(make([]byte, maxPreviewBytes+1)).Truncated {
		t.Fatal("unbounded or binary preview")
	}
}

type sampleChannel struct {
	tags  []uint64
	fail  bool
	reads int
}

func (s *sampleChannel) Get(name string, ack bool) (amqp.Delivery, bool, error) {
	if ack || name != "orders" {
		return amqp.Delivery{}, false, errors.New("invalid get")
	}
	if s.fail && s.reads == 1 {
		return amqp.Delivery{}, false, errors.New("lost connection")
	}
	s.reads++
	return amqp.Delivery{DeliveryTag: uint64(s.reads), Body: []byte("sample"), MessageCount: uint32(2 - s.reads)}, true, nil
}
func (s *sampleChannel) Nack(tag uint64, multiple, requeue bool) error {
	if !multiple || !requeue {
		return errors.New("unsafe nack")
	}
	s.tags = append(s.tags, tag)
	return nil
}

func TestRabbitSampleRequeuesWholeBatchEvenOnError(t *testing.T) {
	for _, fail := range []bool{true, false} {
		ch := &sampleChannel{fail: fail}
		rows, err := sampleRabbitMessages(context.Background(), ch, "orders", 5)
		if (err != nil) != fail || len(ch.tags) != 1 || ch.tags[0] != uint64(ch.reads) || (!fail && len(rows) != 2) {
			t.Fatalf("rows=%v channel=%+v err=%v", rows, ch, err)
		}
	}
}

type rocketReader struct{ offsets []int64 }

func (r *rocketReader) PullFrom(_ context.Context, _ *primitive.MessageQueue, offset int64, n int) (*primitive.PullResult, error) {
	r.offsets = append(r.offsets, offset)
	result := &primitive.PullResult{Status: primitive.PullOffsetIllegal, MinOffset: 70, MaxOffset: 100}
	if offset >= 70 && offset < 100 {
		result.Status = primitive.PullFound
		result.SetMessageExts([]*primitive.MessageExt{{Message: *primitive.NewMessage("events", []byte("entry")).WithTag("checkout"), QueueOffset: offset}})
	}
	return result, nil
}

func TestRocketSampleRespectsRetainedRange(t *testing.T) {
	for start, want := range map[string]string{"latest": "95", "earliest": "70", "offset": "77"} {
		input := messageRead{Start: start, Offset: "77", Limit: 5}
		reader := &rocketReader{}
		rows, err := pullRocketMessages(context.Background(), reader, &primitive.MessageQueue{}, input)
		if err != nil || len(rows) != 1 || rows[0].Offset != want || rows[0].Tag != "checkout" {
			t.Fatalf("start=%s offsets=%v err=%v", start, reader.offsets, err)
		}
	}
}

func TestMessagePreviewUTF8Boundary(t *testing.T) {
	for _, suffix := range []string{"中", "😀", "é"} {
		for n := 1; n < len(suffix); n++ {
			prefix := strings.Repeat("a", maxPreviewBytes-n)
			input := prefix + suffix
			row := previewMessage([]byte(input))
			if !row.Truncated || row.Binary || row.Bytes != len(input) || row.Value != prefix {
				t.Errorf("字符 %q 在第 %d 字节被截断", suffix, n)
			}
		}
	}
	if !previewMessage(append([]byte(strings.Repeat("a", maxPreviewBytes-1)), 0xff, 1)).Binary {
		t.Error("非法 UTF-8 应保留二进制预览")
	}
}
