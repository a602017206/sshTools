package service

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenSearchRESTWithoutElasticHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "reader" || pass != "example" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/":
			io.WriteString(w, `{"version":{"distribution":"opensearch"}}`)
		case "/_cat/indices":
			io.WriteString(w, `[{"index":"logs"}]`)
		case "/_cluster/health":
			io.WriteString(w, `{"status":"green"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	cfg := NativeDatabaseConfig{Type: NativeDatabaseTypeOpenSearch, Host: "127.0.0.1", Port: port, User: "reader", Password: "example", Timeout: 2 * time.Second}
	ctx := context.Background()
	session, err := NewDefaultElasticsearchNativeProvider().Connect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	rows, err := session.ListPrimaryResources(ctx)
	if err != nil || len(rows) != 1 || rows[0].Name != "logs" {
		t.Fatalf("indices: %v %v", rows, err)
	}
	client := session.(*elasticsearchNativeSession).client.(*elasticsearchGoClient)
	result, err := client.PerformRequest(ctx, "GET", "/_cluster/health", "")
	if err != nil || !strings.Contains(result.Content, "green") {
		t.Fatalf("health: %v %v", result, err)
	}
	for _, path := range []string{"//example.invalid", "http://example.invalid/"} {
		if _, err := client.perform(ctx, http.MethodGet, path, nil); err == nil {
			t.Fatal("unexpected external path")
		}
	}
}

func TestMemcachedItemProtocol(t *testing.T) {
	for _, key := range []string{"", "a b", "a\r\nstats", strings.Repeat("x", 251)} {
		if _, err := cacheWriteRequest(key, "delete", ""); err == nil {
			t.Fatal("invalid key accepted")
		}
	}
	for _, payload := range []string{`{"ttl":-1}`, `{"ttl":2592001}`, `{"binary":true}`} {
		if _, err := cacheWriteRequest("k", "add", payload); err == nil {
			t.Fatal(payload)
		}
	}
	if _, err := cacheWriteRequest("k", "cas", `{"token":"12\r\n"}`); err == nil {
		t.Fatal("invalid token")
	}
	for _, line := range []string{"VALUE k 2 1048577 5\r\n", "VALUE k 0 3 1\r\nabc\r\n", "VALUE other 0 1 1\r\na\r\nEND\r\n"} {
		if _, err := readCacheItem(bufio.NewReader(strings.NewReader(line)), "k"); err == nil {
			t.Fatal("bad response accepted")
		}
	}
	for _, tc := range []struct {
		line          string
		found, binary bool
	}{
		{"END\r\n", false, false}, {"VALUE k 0 0 1\r\n\r\nEND\r\n", true, false}, {"VALUE k 0 1 2\r\n\xff\r\nEND\r\n", true, true},
	} {
		got, err := readCacheItem(bufio.NewReader(strings.NewReader(tc.line)), "k")
		if err != nil || got.Found != tc.found || got.Binary != tc.binary {
			t.Fatalf("item: %+v, %v", got, err)
		}
	}
}

func TestMemcachedWorkbenchTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		for _, pair := range [][2]string{
			{"stats\r\n", "STAT curr_items 1\r\nEND\r\n"},
			{"gets k\r\n", "VALUE k 3 5 9007199254740993\r\n值\r\n\r\nEND\r\n"},
			{"cas k 3 10 3 9007199254740993\r\n新\r\n", "EXISTS\r\n"},
			{"add k 0 0 2\r\nok\r\n", "STORED\r\n"},
			{"delete k\r\n", "DELETED\r\n"},
		} {
			conn, e := ln.Accept()
			if e != nil {
				done <- e
				return
			}
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			raw := make([]byte, len(pair[0]))
			_, e = io.ReadFull(conn, raw)
			if e != nil || string(raw) != pair[0] {
				conn.Close()
				done <- fmt.Errorf("request: %q %v", raw, e)
				return
			}
			_, e = io.WriteString(conn, pair[1])
			conn.Close()
			if e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	cfg := NativeDatabaseConfig{Type: NativeDatabaseTypeMemcached, Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}
	client, err := NewDefaultMemcachedNativeProvider().Connect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	s := client.(*memcachedNativeSession)
	res, err := s.ExecuteQuery(ctx, "", "k", "gets")
	var item cacheItem
	if err != nil || json.Unmarshal([]byte(res.Content), &item) != nil || item.Token != "9007199254740993" || item.Value != "值\r\n" {
		t.Fatalf("%v, %v", res, err)
	}
	if _, err = s.MutateResource(ctx, "", "k", "cas", `{"token":"9007199254740993","flags":3,"ttl":10,"value":"新"}`); err == nil || !strings.Contains(err.Error(), "版本") {
		t.Fatalf("conflict %v", err)
	}
	if _, err = s.MutateResource(ctx, "", "k", "add", `{"value":"ok"}`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.MutateResource(ctx, "", "k", "delete", ""); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRabbitMQWorkbenchUsesQueueSnapshotsOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/api/queues/%2F" || user != "reader" || password != "example" {
			t.Errorf("队列监控请求不符合预期 %s %s", r.Method, r.URL.EscapedPath())
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.WriteString(w, `[{"name":"orders","type":"quorum","node":"node-a","state":"running","messages":8,"messages_ready":6,"messages_unacknowledged":2}]`)
	}))
	defer srv.Close()
	session := &rabbitMQNativeSession{client: &rabbitMQClient{
		host: "127.0.0.1", mgmtPort: srv.Listener.Addr().(*net.TCPAddr).Port, vhost: "/", user: "reader", password: "example", timeout: time.Second,
	}}
	ctx := context.Background()
	result, err := session.DescribeSession(ctx)
	var rows []rabbitMQQueueInfo
	if err != nil || json.Unmarshal([]byte(result.Content), &rows) != nil || len(rows) != 1 {
		t.Fatalf("队列快照异常 %v %s", err, result.Content)
	}
	row := rows[0]
	if row.Name != "orders" || row.Consumers != nil || queueMetric(row.Ready) != "6" || queueMetric(row.Unacked) != "2" || row.State != "running" || row.QueueType != "quorum" {
		t.Fatalf("队列指标不匹配 %+v", row)
	}
	detail, err := session.DescribeResource(ctx, "", "orders")
	if err != nil || !strings.Contains(detail.Summary, "消费者 —") {
		t.Fatalf("未报告的消费者数量应显示未知 %v %+v", err, detail)
	}
}
