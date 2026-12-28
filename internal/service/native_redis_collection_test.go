package service

import (
	"context"
	"strings"
	"testing"
)

func TestRedisItemRouting(t *testing.T) {
	session := redisNativeSession{client: &fakeRedisNativeClient{}}
	ctx := context.Background()
	result, err := session.ExecuteQuery(ctx, "0", "a b", `{"mode":"collection","type":"hash","search":"x *"}`)
	if err != nil || result.Summary != "a b" || result.Content != "x *" {
		t.Fatalf("query routing: %v %v", result, err)
	}
	changed, err := session.MutateResource(ctx, "0", "a b", "collection_item", `{"action":"add"}`)
	if err != nil || changed.Summary != "a b" || changed.Content != `{"action":"add"}` {
		t.Fatalf("item routing: %v %v", changed, err)
	}
}

func TestRedisCollectionCursorAndPreview(t *testing.T) {
	cursor, skip, err := collectionCursor("18446744073709551615:17")
	if err != nil || cursor != ^uint64(0) || skip != 17 {
		t.Fatalf("cursor %d offset %d err %v", cursor, skip, err)
	}
	for _, s := range []string{"-1", "0:-3", "x:2", "2:3:4", "18446744073709551616"} {
		if _, _, err := collectionCursor(s); err == nil {
			t.Fatalf("invalid cursor accepted: %s", s)
		}
	}
	item := redisItem{Field: "Title", Value: " X*Y ", Score: "-13.5"}
	for _, q := range []string{"tit", "x*", "-13", " x*y "} {
		if !item.matches(q) {
			t.Errorf("missing match for %s", q)
		}
	}
	if item.matches("x*y?") || item.preview().ReadOnly {
		t.Fatal("expected literal match and editable row")
	}
	for _, row := range []redisItem{{Field: string([]byte{255})}, {Value: strings.Repeat("x", redisItemLimit+1)}} {
		if !row.preview().ReadOnly {
			t.Fatal("unsafe preview editable")
		}
	}
}

func TestRedisItemChangeValidation(t *testing.T) {
	empty := ""
	negative := int64(-1)
	invalid := []redisItemChange{
		{Type: "list", Action: "delete"},
		{Type: "list", Action: "edit", Original: &redisItem{Index: -1}, Value: &empty},
		{Type: "hash", Action: "delete", Original: &redisItem{ReadOnly: true}},
		{Type: "hash", Action: "edit", Original: &redisItem{}},
		{Type: "set", Action: "up", Original: &redisItem{}},
		{Type: "set", Action: "ttl", TTL: &negative},
		{Type: "zset", Action: "add", Score: "NaN", Value: &empty},
		{Type: "list", Action: "save"},
		{Type: "string", Action: "add", Value: &empty},
	}
	for _, m := range invalid {
		if m.validate() == nil {
			t.Errorf("accepted invalid payload: %+v", m)
		}
	}
	if err := (redisItemChange{Type: "hash", Action: "add", Value: &empty}).validate(); err != nil {
		t.Fatal(err)
	}
}
