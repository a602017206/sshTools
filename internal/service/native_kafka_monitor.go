package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
)

type kafkaBroker struct {
	ID      int32   `json:"id"`
	Address string  `json:"address"`
	Rack    *string `json:"rack,omitempty"`
}
type kafkaPartition struct {
	ID       int32   `json:"id"`
	Leader   int32   `json:"leader"`
	Replicas []int32 `json:"replicas"`
	ISR      []int32 `json:"isr"`
	Offline  []int32 `json:"offline,omitempty"`
	Start    string  `json:"start,omitempty"`
	End      string  `json:"end,omitempty"`
	Error    string  `json:"error,omitempty"`
}
type kafkaTopic struct {
	Name       string           `json:"name"`
	UID        string           `json:"uid"`
	Partitions []kafkaPartition `json:"partitions"`
	Error      string           `json:"error,omitempty"`
}
type kafkaGroup struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	Coordinator int32  `json:"coordinator"`
}
type kafkaSnapshot struct {
	Cluster     string        `json:"cluster"`
	Controller  int32         `json:"controller"`
	SampledAt   int64         `json:"sampledAt"`
	Brokers     []kafkaBroker `json:"brokers"`
	Topics      []kafkaTopic  `json:"topics"`
	Groups      []kafkaGroup  `json:"groups"`
	GroupError  string        `json:"groupError,omitempty"`
	OffsetError string        `json:"offsetError,omitempty"`
}
type kafkaMonitor interface {
	snapshot(context.Context) (kafkaSnapshot, error)
	groupLag(context.Context, string) (kafkaGroupDetail, error)
}

func (s *kafkaNativeSession) DescribeSession(ctx context.Context) (NativeResourceDetails, error) {
	monitor, ok := s.client.(kafkaMonitor)
	if !ok {
		return NativeResourceDetails{}, ErrNativeOperationUnsupported
	}
	snap, err := monitor.snapshot(ctx)
	if err != nil {
		return NativeResourceDetails{}, err
	}
	content, err := json.Marshal(snap)
	return NativeResourceDetails{Kind: NativeResourceKindCollection, Name: snap.Cluster, Summary: fmt.Sprintf("%d 个 Broker · %d 个业务 Topic", len(snap.Brokers), len(snap.Topics)), Content: string(content)}, err
}

// 独立的只读路径，避免把监控请求解释为读取消息。
func (s *kafkaNativeSession) ExecuteQuery(ctx context.Context, parent, name, query string) (NativeQueryResult, error) {
	if parent != "kafka-group" {
		return s.messageOperations.ExecuteQuery(ctx, parent, name, query)
	}
	if strings.TrimSpace(name) == "" || query != "lag" {
		return NativeQueryResult{}, errors.New("请指定要检查的消费组")
	}
	monitor, ok := s.client.(kafkaMonitor)
	if !ok {
		return NativeQueryResult{}, ErrNativeOperationUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	detail, err := monitor.groupLag(ctx, name)
	if err != nil {
		return NativeQueryResult{}, err
	}
	content, err := json.Marshal(detail)
	return NativeQueryResult{Summary: detail.State, Content: string(content)}, err
}

func kafkaOffset(o kadm.ListedOffset, ok bool) string {
	if !ok || o.Err != nil || o.Offset < 0 {
		return ""
	}
	return strconv.FormatInt(o.Offset, 10)
}

func (c *kafkaFranzClient) snapshot(ctx context.Context) (kafkaSnapshot, error) {
	admin := kadm.NewClient(c.client)
	meta, err := admin.Metadata(ctx)
	if err != nil {
		return kafkaSnapshot{}, err
	}
	snap := kafkaSnapshot{Cluster: meta.Cluster, Controller: meta.Controller, Brokers: []kafkaBroker{}, Topics: []kafkaTopic{}, Groups: []kafkaGroup{}}
	for _, b := range meta.Brokers {
		snap.Brokers = append(snap.Brokers, kafkaBroker{b.NodeID, net.JoinHostPort(b.Host, strconv.Itoa(int(b.Port))), b.Rack})
	}
	var names []string
	count := 0
	for _, t := range meta.Topics.Sorted() {
		if t.IsInternal {
			continue
		}
		topic := kafkaTopic{Name: t.Topic, UID: t.ID.String(), Partitions: []kafkaPartition{}}
		if t.Err != nil {
			topic.Error = t.Err.Error()
		} else if len(t.Partitions) > 0 {
			names = append(names, t.Topic)
		}
		for _, p := range t.Partitions.Sorted() {
			part := kafkaPartition{ID: p.Partition, Leader: p.Leader, Replicas: p.Replicas, ISR: p.ISR, Offline: p.OfflineReplicas}
			// kafka 协议里的空 ISR 是已知的零个同步副本，不能序列化成未知状态。
			if part.ISR == nil && p.Err == nil {
				part.ISR = []int32{}
			}
			if p.Err != nil {
				part.Error = p.Err.Error()
			}
			topic.Partitions = append(topic.Partitions, part)
			count++
		}
		snap.Topics = append(snap.Topics, topic)
	}
	// 即使无消费组或位点权限也能看到拓扑。空主题列表不能传给 kadm，否则会扫描全部主题。
	extra, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var groups kadm.ListedGroups
	var starts, ends kadm.ListedOffsets
	var listErr, startErr, endErr error
	wg.Add(1)
	go func() { defer wg.Done(); groups, listErr = admin.ListGroups(extra) }()
	if count > 10000 {
		snap.OffsetError = "业务分区超过 10,000，已跳过全量位点采样"
	} else if len(names) > 0 {
		wg.Add(2)
		go func() { defer wg.Done(); starts, startErr = admin.ListStartOffsets(extra, names...) }()
		go func() {
			defer wg.Done()
			ends, endErr = admin.ListEndOffsets(extra, names...)
			snap.SampledAt = time.Now().UnixMilli()
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return kafkaSnapshot{}, ctx.Err()
	}
	if snap.SampledAt == 0 {
		snap.SampledAt = time.Now().UnixMilli()
	}
	if listErr != nil {
		snap.GroupError = listErr.Error()
	}
	for _, g := range groups.Sorted() {
		if g.ProtocolType == "" || g.ProtocolType == "consumer" {
			snap.Groups = append(snap.Groups, kafkaGroup{g.Group, g.State, g.Coordinator})
		}
	}
	if err := errors.Join(startErr, endErr); err != nil {
		snap.OffsetError = err.Error()
	}
	for _, t := range snap.Topics {
		for i := range t.Partitions {
			p := &t.Partitions[i]
			p.Start = kafkaOffset(starts.Lookup(t.Name, p.ID))
			p.End = kafkaOffset(ends.Lookup(t.Name, p.ID))
			if (p.Start == "" || p.End == "") && snap.OffsetError == "" {
				snap.OffsetError = "部分分区未返回位点，请检查读取权限和 Leader 状态"
			}
		}
	}
	return snap, nil
}

type kafkaLagRow struct {
	Topic     string `json:"topic"`
	Partition int32  `json:"partition"`
	Client    string `json:"client,omitempty"`
	Host      string `json:"host,omitempty"`
	Commit    string `json:"commit,omitempty"`
	Start     string `json:"start,omitempty"`
	End       string `json:"end,omitempty"`
	Lag       string `json:"lag,omitempty"`
	Error     string `json:"error,omitempty"`
}
type kafkaGroupDetail struct {
	kafkaGroup
	Members  int           `json:"members"`
	Protocol string        `json:"protocol"`
	Rows     []kafkaLagRow `json:"rows"`
}

func (c *kafkaFranzClient) groupLag(ctx context.Context, group string) (kafkaGroupDetail, error) {
	results, err := kadm.NewClient(c.client).Lag(ctx, group)
	if err != nil {
		return kafkaGroupDetail{}, err
	}
	g, ok := results[group]
	if !ok {
		return kafkaGroupDetail{}, errors.New("未获得消费组位点，请检查组名和权限")
	}
	if err := g.Error(); err != nil {
		return kafkaGroupDetail{}, err
	}
	detail := kafkaGroupDetail{kafkaGroup: kafkaGroup{group, g.State, g.Coordinator.NodeID}, Members: len(g.Members), Protocol: g.Protocol, Rows: []kafkaLagRow{}}
	for _, l := range g.Lag.Sorted() {
		row := kafkaLagRow{Topic: l.Topic, Partition: l.Partition}
		if l.Member != nil {
			row.Client = l.Member.ClientID
			row.Host = l.Member.ClientHost
		}
		if l.Err != nil {
			row.Error = l.Err.Error()
		} else {
			row.End = kafkaOffset(l.End, true)
			row.Start = kafkaOffset(l.Start, true)
			if l.Commit.At >= 0 {
				row.Commit = strconv.FormatInt(l.Commit.At, 10)
				if l.End.Offset < l.Commit.At {
					row.Error = "提交位点超过日志末尾"
				} else if l.Lag >= 0 {
					row.Lag = strconv.FormatInt(l.Lag, 10)
				}
				if row.Start != "" && l.Commit.At < l.Start.Offset {
					row.Error = "提交位点早于保留范围"
				}
			}
		}
		detail.Rows = append(detail.Rows, row)
	}
	return detail, nil
}
