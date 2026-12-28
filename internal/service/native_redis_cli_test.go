package service

import (
	"reflect"
	"testing"
)

func TestRedisConsoleArguments(t *testing.T) {
	for command, want := range map[string][]any{
		`SET "a b" '{"id": 123, "value":"a\nb"}'`: {"SET", "a b", `{"id": 123, "value":"a\nb"}`},
		`ECHO "a\tb\"c"`:     {"ECHO", "a\tb\"c"},
		`SET a\ b ""`:        {"SET", "a b", ""},
		`HSET 键 '' {"id":1}`: {"HSET", "键", "", `{"id":1}`},
	} {
		got, err := tokenizeRedisCLI(command)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %#v, %v", command, got, err)
		}
	}
	for _, bad := range []string{`GET "abc`, `SET a 'foo'b`, "PING\nPING", `''`} {
		if _, err := tokenizeRedisCLI(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, bad := range []string{`"flushall"`, "select 1", "MULTI", "AUTH secret", "CLIENT REPLY OFF"} {
		args, err := tokenizeRedisCLI(bad)
		if err != nil || validateRedisCLI(args, false) == nil {
			t.Errorf("unsafe %q", bad)
		}
	}
	for _, cmd := range []string{"MEMORY PURGE", "SET x y", "XREADGROUP GROUP g c STREAMS k >"} {
		args, _ := tokenizeRedisCLI(cmd)
		if validateRedisCLI(args, true) == nil {
			t.Errorf("write %q", cmd)
		}
	}
	if err := validateRedisCLI([]any{"XRANGE", "s", "-", "+"}, true); err != nil {
		t.Fatal(err)
	}
	got := redisCommandResult([]any{map[any]any{"field": []byte("value")}})
	if !reflect.DeepEqual(got, []any{map[string]any{"field": "value"}}) {
		t.Fatal(got)
	}
}
