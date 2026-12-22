package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestTemplateHTTPRoundTrip(t *testing.T) {
	ctx := context.Background()
	const definition = `{"index_patterns":["events-*"],"priority":42,"_meta":{"id":9007199254740993}}`
	const component = `{"template":{"settings":{"number_of_replicas":"1"}}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "GET /_index_template":
			if r.URL.Query().Get("filter_path") == "" {
				t.Error("expected filtered list")
			}
			fmt.Fprint(w, `{"index_templates":[{"name":"orders"}]}`)
		case "GET /_index_template/orders":
			fmt.Fprint(w, `{"index_templates":[{"name":"orders","index_template":`+definition+`}]}`)
		case "GET /_component_template/orders":
			fmt.Fprint(w, `{"component_templates":[{"name":"orders","component_template":`+component+`}]}`)
		case "GET /_template/orders":
			fmt.Fprint(w, `{"orders":`+definition+`}`)
		case "POST /_index_template/_simulate":
			if string(body) != definition {
				t.Error("unexpected simulation definition")
			}
			fmt.Fprint(w, `{"template":{},"overlapping":[]}`)
		case "PUT /_index_template/new", "PUT /_component_template/new", "PUT /_template/new":
			if r.URL.Query().Get("create") != "true" {
				t.Error("create must fail on existing name")
			}
			fmt.Fprint(w, `{"acknowledged":true}`)
		case "PUT /_index_template/orders":
			if r.URL.RawQuery != "" || string(body) != definition {
				t.Error("definition changed on save")
			}
			fmt.Fprint(w, `{"acknowledged":true}`)
		case "PUT /_index_template/unconfirmed":
			fmt.Fprint(w, `{"acknowledged":false}`)
		case "POST /orders/_doc":
			fmt.Fprint(w, `{"result":"created"}`)
		case "PUT /orders/_doc/doc1":
			fmt.Fprint(w, `{"result":"updated"}`)
		default:
			t.Errorf("unexpected operation %s %s", r.Method, r.URL)
			http.Error(w, "unexpected", 400)
		}
	}))
	defer server.Close()
	endpoint, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(endpoint.Port())
	client, err := (elasticsearchGoClientFactory{}).New(NativeDatabaseConfig{Host: endpoint.Hostname(), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session := &elasticsearchNativeSession{client: client}
	list, err := session.ExecuteQuery(ctx, "index_template", "", "")
	if err != nil || !strings.Contains(list.Content, "orders") {
		t.Fatalf("list: %v %v", list, err)
	}
	for kind, body := range map[string]string{"index_template": definition, "component_template": component, "template": definition} {
		result, err := session.ExecuteQuery(ctx, kind, "orders", "")
		if err != nil || strings.Join(strings.Fields(result.Content), "") != body {
			t.Fatalf("%s: %s %v", kind, result.Content, err)
		}
		if _, err := session.MutateResource(ctx, kind, "new", "create_template", body); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := session.ExecuteQuery(ctx, "simulate_index_template", "", definition); err != nil {
		t.Fatal(err)
	}
	if _, err := session.MutateResource(ctx, "index_template", "orders", "update_template", definition); err != nil {
		t.Fatal(err)
	}
	if _, err := session.MutateResource(ctx, "index_template", "unconfirmed", "update_template", definition); err == nil {
		t.Fatal("missing acknowledgement")
	}
	for _, payload := range []string{`{"document":{}}`, `{"id":"doc1","document":{}}`} {
		if _, err := session.MutateResource(ctx, "", "orders", "index_document", payload); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTemplateValidationAndSearchErrors(t *testing.T) {
	for _, name := range []string{"a/b", "_simulate", "..", "x,y", "a?create=false", "*", "a%2fb"} {
		if _, err := templatePath("index_template", name); err == nil {
			t.Fatal(name)
		}
	}
	for _, body := range []string{"{}", "null", "[]", `{"index_patterns":[""]}`, `{"index_patterns":"*"}`} {
		if err := validateTemplateBody("index_template", body); err == nil {
			t.Fatal(body)
		}
	}
	if err := validateTemplateBody("component_template", `{"template":[]}`); err == nil {
		t.Fatal("invalid template")
	}
	if _, err := readElasticsearchJSON(strings.NewReader("{} "), 2); err == nil {
		t.Fatal("truncated output accepted")
	}
	if err := validateElasticsearchDevTools("PUT", "/_index_template/orders"); err == nil {
		t.Fatal("unexpected write")
	}
	for _, body := range []string{"null", "[]", `{"size":-1}`, `{"from":1.5}`, `{}{}`} {
		if _, err := normalizeElasticsearchQuery(body); err == nil {
			t.Fatal(body)
		}
	}
	raw, err := normalizeElasticsearchQuery(`{"query":{"term":{"id":9007199254740993}}}`)
	if err != nil || !json.Valid(raw) || !strings.Contains(string(raw), "9007199254740993") {
		t.Fatalf("numeric precision: %s %v", raw, err)
	}
}
