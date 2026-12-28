package service

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestKafkaMonitoring(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(3), kfake.SeedTopics(2, "orders"))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	host, port, _ := net.SplitHostPort(cluster.ListenAddrs()[0])
	n, _ := strconv.Atoi(port)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session, err := NewDefaultKafkaNativeProvider().Connect(ctx, NativeDatabaseConfig{Type: NativeDatabaseTypeKafka, Host: host, Port: n})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	s := session.(*kafkaNativeSession)
	client := s.client.(*kafkaFranzClient).client
	for i := 0; i < 3; i++ {
		if err := client.ProduceSync(ctx, &kgo.Record{Topic: "orders", Partition: 1, Value: []byte("demo")}).FirstErr(); err != nil {
			t.Fatal(err)
		}
	}
	admin := kadm.NewClient(client)
	if err := admin.CommitAllOffsets(ctx, "orders-cg", kadm.Offsets{"orders": {1: {At: 1, LeaderEpoch: -1}}}); err != nil {
		t.Fatal(err)
	}
	details, err := s.DescribeSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var snap kafkaSnapshot
	if err = json.Unmarshal([]byte(details.Content), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Brokers) != 3 || len(snap.Topics) != 1 || len(snap.Topics[0].Partitions) != 2 || snap.Topics[0].Partitions[1].End != "3" || snap.Topics[0].Partitions[0].Start != "0" || len(snap.Groups) != 1 || snap.Groups[0].Name != "orders-cg" {
		t.Fatal(details.Content)
	}
	for range 2 {
		result, err := s.ExecuteQuery(ctx, "kafka-group", "orders-cg", "lag")
		if err != nil {
			t.Fatal(err)
		}
		var detail kafkaGroupDetail
		if err = json.Unmarshal([]byte(result.Content), &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Name != "orders-cg" || len(detail.Rows) != 2 || detail.Rows[0].Commit != "" || detail.Rows[0].Lag != "" || detail.Rows[1].Commit != "1" || detail.Rows[1].Lag != "2" {
			t.Fatal(result.Content)
		}
	}
	if _, err := s.ExecuteQuery(ctx, "kafka-group", "", "lag"); err == nil {
		t.Fatal("空组名不能扫描所有消费组")
	}
}
func TestKafkaOffsetPrecision(t *testing.T) {
	o := kadm.ListedOffset{Offset: 9223372036854775806}
	if kafkaOffset(o, true) != "9223372036854775806" || kafkaOffset(o, false) != "" {
		t.Fatal("位点转换错误")
	}
	o.Err = context.Canceled
	if kafkaOffset(o, true) != "" {
		t.Fatal("错误的位点不应展示")
	}
}
