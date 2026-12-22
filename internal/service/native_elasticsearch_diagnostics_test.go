package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestElasticsearchDiagnosticQueries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		switch r.Method + " " + r.URL.Path {
		case "GET /_cat/shards", "GET /_cat/shards/orders":
			if r.URL.Query().Get("format") != "json" || !strings.Contains(r.URL.Query().Get("h"), "unassigned.reason") {
				t.Errorf("wrong fields: %s", r.URL)
			}
			fmt.Fprint(w, `[{"state":"UNASSIGNED","index":"orders","unassigned.reason":"NODE_LEFT"}]`)
		case "POST /_cluster/allocation/explain":
			var target map[string]any
			if json.NewDecoder(r.Body).Decode(&target) != nil || len(target) != 3 || target["index"] != "orders" || target["primary"] != false || target["shard"] != float64(0) {
				t.Errorf("unexpected shard target %v", target)
			}
			fmt.Fprint(w, `{"current_state":"unassigned","can_allocate":"no"}`)
		case "POST /orders/_analyze":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["text"] != "Hello" || input["filter"] != nil || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("unexpected payload %v", input)
			}
			if input["analyzer"] == "absent" {
				http.Error(w, "analyzer missing", 400)
				return
			}
			if input["field"] != "name" && input["analyzer"] != "standard" && len(input) != 1 {
				t.Errorf("unexpected analyzer: %v", input)
			}
			fmt.Fprint(w, `{"tokens":[{"token":"hello","position":0,"start_offset":0,"end_offset":5}]}`)
		case "POST /orders/_search":
			var body struct {
				Aggs map[string]json.RawMessage `json:"aggs"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Aggs) != 2 {
				t.Errorf("lost aggs: %v", body)
			}
			fmt.Fprint(w, `{"hits":{"hits":[],"total":0},"aggregations":{"trend":{"interval":"1h","buckets":[]},"top":{"buckets":[{"key":9007199254740993,"doc_count":1}]}}}`)
		default:
			t.Errorf("unexpected path: %s %s", r.Method, r.URL)
			http.Error(w, "bad path", 404)
		}
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	client, err := (elasticsearchGoClientFactory{}).New(NativeDatabaseConfig{Host: u.Hostname(), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	s := &elasticsearchNativeSession{client: client}
	ctx := context.Background()
	for _, query := range []string{`{}`, `{"primary":true}`, `{"shard":0}`, `{"shard":-1,"primary":false}`} {
		if _, err := s.ExecuteQuery(ctx, "allocation", "orders", query); err == nil {
			t.Fatalf("invalid target %s", query)
		}
	}
	allocation, err := s.ExecuteQuery(ctx, "allocation", "orders", `{"index":"ignored","shard":0,"primary":false,"other":true}`)
	if err != nil || !strings.Contains(allocation.Content, "can_allocate") {
		t.Fatalf("allocation: %v %v", allocation, err)
	}
	for _, index := range []string{"", "orders"} {
		result, err := s.ExecuteQuery(ctx, "shards", index, "")
		if err != nil || !strings.Contains(result.Content, "NODE_LEFT") {
			t.Fatalf("shards: %v %v", result, err)
		}
	}
	for _, query := range []string{`{"text":"Hello"}`, `{"field":"name","text":"Hello"}`, `{"text":"Hello","analyzer":"standard","filter":["unexpected"]}`} {
		result, err := s.ExecuteQuery(ctx, "analyze", "orders", query)
		if err != nil || !strings.Contains(result.Content, "hello") {
			t.Fatalf("analyze: %v %v", result, err)
		}
	}
	for _, index := range []string{"..", "/", "*", "a,b", "_all", "a?name=x", "a%2fb"} {
		if _, err := s.ExecuteQuery(ctx, "shards", index, ""); err == nil {
			t.Fatal(index)
		}
	}
	if _, err := s.ExecuteQuery(ctx, "analyze", "", `{"text":"Hello"}`); err == nil {
		t.Fatal("missing index")
	}
	for _, bad := range []string{"{", "{}", `{"text":"Hello","field":"a","analyzer":"b"}`, `{"text":"Hello","analyzer":"absent"}`, `{"text":"` + strings.Repeat("x", 16385) + `"}`} {
		if _, err := s.ExecuteQuery(ctx, "analyze", "orders", bad); err == nil {
			t.Fatal("expected invalid request or API error")
		}
	}
	result, err := s.ExecuteQuery(ctx, "", "orders", `{"query":{"match_all":{}},"aggs":{"trend":{"auto_date_histogram":{"field":"time","buckets":32}},"top":{"terms":{"field":"status","size":5}}}}`)
	if err != nil || !strings.Contains(result.Content, "9007199254740993") {
		t.Fatalf("aggregation: %v %v", result, err)
	}
}
