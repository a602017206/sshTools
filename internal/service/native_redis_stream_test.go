package service

import (
	"context"
	"strings"
	"testing"
)

func TestRedisStreamRouting(t *testing.T) {
	s := redisNativeSession{client: &fakeRedisNativeClient{}}
	ctx := context.Background()
	q, e := s.ExecuteQuery(ctx, "0", "events 42", `{"mode":"stream","type":"pending"}`)
	if e != nil || q.Summary != "events 42" || q.Content != "pending" {
		t.Fatal(q, e)
	}
	r, e := s.MutateResource(ctx, "0", "events 42", "stream", `{"action":"add"}`)
	if e != nil || r.Summary != "events 42" || r.Content != `{"action":"add"}` {
		t.Fatal(r, e)
	}
}
func TestRedisStreamEntry(t *testing.T) {
	entry, err := decodeStreamEntry([]any{"18446744073709551615-12", []any{"x", "old", "x", "New *", "json", strings.Repeat("x", redisItemLimit+1)}})
	if err != nil || entry.Count != 3 || entry.Fields[0].Value != "old" || entry.Fields[1].Value != "New *" {
		t.Fatal("lost duplicate fields", err)
	}
	if !entry.matches("new *") || !entry.matches("json") || !entry.matches("1615-12") || entry.matches("o?d") {
		t.Fatal("search")
	}
	if !entry.preview(true).Fields[2].Truncated || len(entry.preview(false).Fields[2].Value) > 190 {
		t.Fatal("unbounded preview")
	}
	if _, err := decodeStreamEntry([]any{"1-0", []any{"bad"}}); err == nil {
		t.Fatal("missing field value")
	}
	for _, s := range []string{"1", "*", "-", "1-2-3", "18446744073709551616-1"} {
		if validStreamID(s) {
			t.Fatal(s)
		}
	}
}

func TestRedisStreamChangeValidation(t *testing.T) {
	for _, m := range []streamChange{
		{Action: "add", ID: "*"}, {Action: "delete", ID: "+"}, {Action: "set_id", Group: "g", ID: "*"},
		{Action: "destroy_group"}, {Action: "claim", ID: "1-0", Group: "g", Consumer: "a", Target: "a"},
		{Action: "claim", ID: "1-0", Group: "g", Consumer: "a", Target: "b", MinIdle: -1},
		{Action: "ack", ID: "1-0", Group: "g"}, {Action: "unknown"},
	} {
		if m.validate() == nil {
			t.Fatal("accepted invalid change", m)
		}
	}
	for _, m := range []streamChange{
		{Action: "add", ID: "*", Fields: []streamField{{Name: "body", Value: ""}}},
		{Action: "set_id", Group: "g", ID: "$"}, {Action: "create_group", Group: "g", ID: "0-0"},
		{Action: "claim", ID: "1-0", Group: "g", Consumer: "a", Target: "b"},
	} {
		if err := m.validate(); err != nil {
			t.Fatal(err)
		}
	}
}
