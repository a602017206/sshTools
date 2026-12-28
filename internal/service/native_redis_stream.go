package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

type streamField struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Truncated bool   `json:"truncated,omitempty"`
}

type streamEntry struct {
	ID     string        `json:"id"`
	Fields []streamField `json:"fields"`
	Count  int           `json:"count"`
}

type streamPage struct {
	Items   []streamEntry `json:"items"`
	Total   int64         `json:"total"`
	Next    string        `json:"next"`
	Scanned int           `json:"scanned"`
}

func validStreamID(id string) bool {
	ms, seq, ok := strings.Cut(id, "-")
	if !ok {
		return false
	}
	_, a := strconv.ParseUint(ms, 10, 64)
	_, b := strconv.ParseUint(seq, 10, 64)
	return a == nil && b == nil
}

func streamResult(value any, err error) (NativeQueryResult, error) {
	if err != nil {
		return NativeQueryResult{}, err
	}
	raw, err := json.Marshal(value)
	return NativeQueryResult{Content: string(raw)}, err
}

func (c *redisGoClient) StreamQuery(ctx context.Context, key string, q redisQueryEnvelope) (NativeQueryResult, error) {
	switch q.Type {
	case "messages", "pending":
		if q.Count < 1 || q.Count > 100 || (q.Cursor != "" && !validStreamID(q.Cursor)) {
			return NativeQueryResult{}, fmt.Errorf("无效的 Stream 分页参数")
		}
		if q.Type == "messages" {
			return streamResult(c.streamMessages(ctx, key, q))
		}
		return streamResult(c.streamPending(ctx, key, q))
	case "message":
		if !validStreamID(q.ID) {
			return NativeQueryResult{}, fmt.Errorf("消息 ID 无效")
		}
		rows, err := c.client.Do(ctx, "XRANGE", key, q.ID, q.ID, "COUNT", 1).Slice()
		if err != nil {
			return NativeQueryResult{}, err
		}
		if len(rows) == 0 {
			return NativeQueryResult{}, fmt.Errorf("消息已删除或已被裁剪，无法查看正文")
		}
		entry, err := decodeStreamEntry(rows[0])
		if err != nil {
			return NativeQueryResult{}, err
		}
		return streamResult(entry.preview(true), nil)
	case "groups":
		groups, err := c.client.XInfoGroups(ctx, key).Result()
		items := make([]map[string]any, 0, len(groups))
		for _, g := range groups {
			if !utf8.ValidString(g.Name) {
				return NativeQueryResult{}, fmt.Errorf("消费组名称包含非 UTF-8 数据")
			}
			items = append(items, map[string]any{"name": g.Name, "consumers": g.Consumers, "pending": g.Pending, "lastID": g.LastDeliveredID, "lag": g.Lag})
		}
		return streamResult(items, err)
	case "consumers":
		consumers, err := c.client.XInfoConsumers(ctx, key, q.Group).Result()
		items := make([]map[string]any, 0, len(consumers))
		for _, v := range consumers {
			if !utf8.ValidString(v.Name) {
				return NativeQueryResult{}, fmt.Errorf("消费者名称包含非 UTF-8 数据")
			}
			items = append(items, map[string]any{"name": v.Name, "pending": v.Pending, "idle": v.Idle.Milliseconds()})
		}
		return streamResult(items, err)
	default:
		return NativeQueryResult{}, fmt.Errorf("未知的 Stream 查询")
	}
}

// 使用原始字段序列，避免转成 map 后同名字段丢失。
func decodeStreamEntry(raw any) (streamEntry, error) {
	bad := fmt.Errorf("Stream 消息格式无效")
	row, ok := raw.([]any)
	if !ok || len(row) != 2 {
		return streamEntry{}, bad
	}
	id, ok := row[0].(string)
	if !ok || !validStreamID(id) {
		return streamEntry{}, bad
	}
	fields, ok := row[1].([]any)
	if !ok || len(fields)%2 != 0 {
		return streamEntry{}, bad
	}
	entry := streamEntry{ID: id, Count: len(fields) / 2}
	for i := 0; i < len(fields); i += 2 {
		name, ok1 := fields[i].(string)
		value, ok2 := fields[i+1].(string)
		if !ok1 || !ok2 {
			return streamEntry{}, bad
		}
		entry.Fields = append(entry.Fields, streamField{Name: name, Value: value})
	}
	return entry, nil
}

func (entry streamEntry) matches(search string) bool {
	if search == "" || strings.Contains(entry.ID, search) {
		return true
	}
	for _, f := range entry.Fields {
		if strings.Contains(strings.ToLower(f.Name), search) || strings.Contains(strings.ToLower(f.Value), search) {
			return true
		}
	}
	return false
}

func (entry streamEntry) preview(detail bool) streamEntry {
	limit, budget := 180, 512
	if detail {
		limit, budget = redisItemLimit, 2<<20
	}
	fields := entry.Fields
	entry.Fields = nil
	for _, f := range fields {
		if budget <= 0 || (!detail && len(entry.Fields) == 3) || len(entry.Fields) >= 1000 {
			break
		}
		for _, v := range []*string{&f.Name, &f.Value} {
			size := min(len(*v), min(limit, max(0, budget)))
			if size < len(*v) || !utf8.ValidString(*v) {
				*v = strings.ToValidUTF8((*v)[:size], "�") + "…"
				f.Truncated = true
			}
			budget -= size
		}
		entry.Fields = append(entry.Fields, f)
	}
	return entry
}

func (c *redisGoClient) streamMessages(ctx context.Context, key string, q redisQueryEnvelope) (streamPage, error) {
	total, err := c.client.XLen(ctx, key).Result()
	if err != nil {
		return streamPage{}, err
	}
	page := streamPage{Items: []streamEntry{}, Total: total}
	search := strings.ToLower(q.Search)
	command, start, end := "XREVRANGE", "+", "-"
	if q.Oldest {
		command, start, end = "XRANGE", "-", "+"
	}
	if q.Cursor != "" {
		start = q.Cursor
	}
	// 多读一条，把尚未处理的 ID 留给下一页，避免翻页时新消息挤掉原记录。
	for batch := 0; batch < 6; batch++ {
		n := 64
		if search == "" {
			n = q.Count
		}
		rows, err := c.client.Do(ctx, command, key, start, end, "COUNT", n+1).Slice()
		if err != nil {
			return page, err
		}
		page.Next = ""
		for i, raw := range rows {
			entry, err := decodeStreamEntry(raw)
			if err != nil {
				return page, err
			}
			if i == n || len(page.Items) >= q.Count {
				page.Next = entry.ID
				break
			}
			page.Scanned++
			if entry.matches(search) {
				page.Items = append(page.Items, entry.preview(false))
			}
		}
		if page.Next == "" || len(page.Items) == q.Count {
			break
		}
		start = page.Next
	}
	return page, nil
}

func (c *redisGoClient) streamPending(ctx context.Context, key string, q redisQueryEnvelope) (map[string]any, error) {
	start := q.Cursor
	if start == "" {
		start = "-"
	}
	data, err := c.client.XPendingExt(ctx, &redis.XPendingExtArgs{Stream: key, Group: q.Group, Consumer: q.Consumer, Start: start, End: "+", Count: int64(q.Count + 1)}).Result()
	if err != nil {
		return nil, err
	}
	next := ""
	items := make([]map[string]any, 0, len(data))
	for i, v := range data {
		if i == q.Count {
			next = v.ID
			break
		}
		if !utf8.ValidString(v.Consumer) {
			return nil, fmt.Errorf("消费者名称包含非 UTF-8 数据")
		}
		items = append(items, map[string]any{"id": v.ID, "consumer": v.Consumer, "idle": v.Idle.Milliseconds(), "deliveries": v.RetryCount})
	}
	return map[string]any{"items": items, "next": next}, nil
}
