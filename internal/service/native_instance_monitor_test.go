package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type redisMetricsFixture struct {
	RedisNativeClient
	cluster int
	calls   int
}

func (f *redisMetricsFixture) DoCommand(_ context.Context, args []any) (NativeQueryResult, error) {
	f.calls++
	var value string
	switch fmt.Sprint(args) {
	case "[INFO]":
		value = fmt.Sprintf("# Server\r\ncluster_enabled:%d\r\nconnected_clients:5\r\n", f.cluster)
	case "[CLUSTER INFO]":
		value = "cluster_state:ok\n"
	case "[CLUSTER NODES]":
		return NativeQueryResult{}, fmt.Errorf("NOPERM")
	default:
		panic("非预期命令")
	}
	raw, _ := json.Marshal(map[string]string{"result": value})
	return NativeQueryResult{Content: string(raw)}, nil
}
func TestRedisMonitor(t *testing.T) {
	for enabled := range 2 {
		f := &redisMetricsFixture{cluster: enabled}
		s := &redisNativeSession{client: f}
		resp, err := s.DescribeSession(t.Context())
		var snap map[string]string
		if err != nil || json.Unmarshal([]byte(resp.Content), &snap) != nil || snap["info"] == "" || f.calls != 1+2*enabled {
			t.Fatal(err, resp, f.calls)
		}
		if enabled == 1 && (snap["cluster_info"] == "" || snap["nodesError"] != "NOPERM") {
			t.Fatal(snap)
		}
	}
	if validateRedisCLI([]any{"CLUSTER", "NODES"}, false) == nil {
		t.Fatal("不开放 CLI 集群命令")
	}
}

func TestElasticsearchMonitorLimitedNodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `{"cluster_name":"ops","cluster_uuid":"a"}`)
		case "/_cluster/health":
			fmt.Fprint(w, `{"status":"yellow","number_of_nodes":2,"unassigned_shards":1}`)
		default:
			http.Error(w, "no permission", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	endpoint, _ := url.Parse(srv.URL)
	es := &elasticsearchGoClient{endpoint: endpoint, openSearch: srv.Client()}
	result, err := es.DescribeCluster(t.Context())
	var data map[string]any
	if err != nil || json.Unmarshal([]byte(result.Content), &data) != nil || data["nodeCount"] != 2.0 || data["health"] != "yellow" || data["nodeError"] == nil {
		t.Fatal(result, err)
	}
}
