package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

const (
	redisBatchSize = 128
	redisItemLimit = 256 << 10
)

type redisItem struct {
	Field    string `json:"field"`
	Value    string `json:"value"`
	Score    string `json:"score,omitempty"`
	Index    int64  `json:"index"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

type redisItemPage struct {
	Items   []redisItem `json:"items"`
	Total   int64       `json:"total"`
	Next    string      `json:"next"`
	Scanned int         `json:"scanned"`
}

func collectionLength(ctx context.Context, client redis.Cmdable, kind, key string) (int64, error) {
	switch kind {
	case "hash":
		return client.HLen(ctx, key).Result()
	case "set":
		return client.SCard(ctx, key).Result()
	case "list":
		return client.LLen(ctx, key).Result()
	case "zset":
		return client.ZCard(ctx, key).Result()
	default:
		return 0, fmt.Errorf("不支持的集合类型 %q", kind)
	}
}

// HSCAN / SSCAN 的 COUNT 只是提示。保留批内偏移，不能丢弃超过页长的部分。
func collectionCursor(token string) (uint64, int, error) {
	if token == "" {
		return 0, 0, nil
	}
	raw, offset, hasOffset := strings.Cut(token, ":")
	cursor, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("无效的集合游标")
	}
	if !hasOffset {
		return cursor, 0, nil
	}
	skip, err := strconv.Atoi(offset)
	if err != nil || skip < 0 {
		return 0, 0, fmt.Errorf("无效的批内偏移")
	}
	return cursor, skip, nil
}

func (c *redisGoClient) collectionBatch(ctx context.Context, kind, key string, cursor uint64, total, limit int64) ([]redisItem, uint64, error) {
	var rows []redisItem
	var next uint64
	switch kind {
	case "hash", "set":
		var cmd *redis.ScanCmd
		if kind == "hash" {
			cmd = c.client.HScan(ctx, key, cursor, "", redisBatchSize)
		} else {
			cmd = c.client.SScan(ctx, key, cursor, "", redisBatchSize)
		}
		values, n, err := cmd.Result()
		if err != nil {
			return nil, 0, err
		}
		next = n
		if kind == "hash" {
			if len(values)%2 != 0 {
				return nil, 0, fmt.Errorf("HSCAN 响应缺少字段值")
			}
			for i := 0; i < len(values); i += 2 {
				rows = append(rows, redisItem{Field: values[i], Value: values[i+1]})
			}
		} else {
			for _, v := range values {
				rows = append(rows, redisItem{Value: v})
			}
		}
	case "list", "zset":
		if cursor >= uint64(total) {
			return nil, 0, nil
		}
		start := int64(cursor)
		stop := start + limit - 1
		if kind == "list" {
			values, err := c.client.LRange(ctx, key, start, stop).Result()
			if err != nil {
				return nil, 0, err
			}
			for i, v := range values {
				rows = append(rows, redisItem{Index: start + int64(i), Value: v})
			}
		} else {
			values, err := c.client.ZRangeWithScores(ctx, key, start, stop).Result()
			if err != nil {
				return nil, 0, err
			}
			for i, v := range values {
				member, ok := v.Member.(string)
				if !ok {
					return nil, 0, fmt.Errorf("无法识别 ZSet 成员")
				}
				rows = append(rows, redisItem{Index: start + int64(i), Value: member, Score: strconv.FormatFloat(v.Score, 'g', -1, 64)})
			}
		}
		if len(rows) > 0 && start+int64(len(rows)) < total {
			next = cursor + uint64(len(rows))
		}
	}
	return rows, next, nil
}

func (row redisItem) preview() redisItem {
	for _, p := range []*string{&row.Field, &row.Value} {
		if len(*p) > redisItemLimit || !utf8.ValidString(*p) {
			row.ReadOnly = true
			*p = strings.ToValidUTF8((*p)[:min(len(*p), redisPreviewLimit)], "�") + "…"
		}
	}
	return row
}

func (row redisItem) matches(keyword string) bool {
	return keyword == "" || strings.Contains(strings.ToLower(row.Field), keyword) ||
		strings.Contains(strings.ToLower(row.Value), keyword) || strings.Contains(strings.ToLower(row.Score), keyword)
}

func (c *redisGoClient) CollectionPage(ctx context.Context, key string, q redisQueryEnvelope) (NativeQueryResult, error) {
	if q.Count < 1 || q.Count > 100 {
		return NativeQueryResult{}, fmt.Errorf("每页条数应在 1 到 100 之间")
	}
	cursor, skip, err := collectionCursor(q.Cursor)
	if err != nil {
		return NativeQueryResult{}, err
	}
	total, err := collectionLength(ctx, c.client, q.Type, key)
	if err != nil {
		return NativeQueryResult{}, err
	}
	if total == 0 {
		return NativeQueryResult{}, fmt.Errorf("键已过期或不存在，请重新扫描")
	}
	page := redisItemPage{Items: []redisItem{}, Total: total}
	keyword := strings.ToLower(q.Search)
	// 稀疏匹配分次返回，前端可以中止或继续查找。
	bytes := 0
	ordered := q.Type == "list" || q.Type == "zset"
	limit := int64(redisBatchSize)
	if ordered && keyword == "" {
		limit = int64(q.Count)
	}
	for batch := 0; batch < 8; batch++ {
		rows, next, err := c.collectionBatch(ctx, q.Type, key, cursor, total, limit)
		if err != nil {
			return NativeQueryResult{}, err
		}
		if skip > len(rows) {
			return NativeQueryResult{}, fmt.Errorf("集合已变化，请刷新后重试")
		}
		for i := skip; i < len(rows); i++ {
			page.Scanned++
			if rows[i].matches(keyword) {
				item := rows[i].preview()
				page.Items = append(page.Items, item)
				bytes += len(item.Field) + len(item.Value)
			}
			if len(page.Items) == q.Count || bytes >= 2<<20 {
				if ordered && rows[i].Index+1 < total {
					page.Next = strconv.FormatInt(rows[i].Index+1, 10)
				} else if i+1 < len(rows) {
					page.Next = fmt.Sprintf("%d:%d", cursor, i+1)
				} else if next != 0 {
					page.Next = strconv.FormatUint(next, 10)
				}
				return page.result()
			}
		}
		if next == 0 {
			return page.result()
		}
		cursor, skip = next, 0
	}
	page.Next = strconv.FormatUint(cursor, 10)
	return page.result()
}

func (page redisItemPage) result() (NativeQueryResult, error) {
	data, err := json.Marshal(page)
	return NativeQueryResult{Summary: fmt.Sprintf("返回 %d 项", len(page.Items)), Content: string(data)}, err
}

// 保留既有详情格式供其他调用者预览，界面的单项编辑独立分页。
func (c *redisGoClient) collectionPreview(ctx context.Context, kind, key string, data map[string]any) error {
	length, err := collectionLength(ctx, c.client, kind, key)
	if err != nil {
		return err
	}
	rows, _, err := c.collectionBatch(ctx, kind, key, 0, length, redisCollectionPreviewLimit)
	if err != nil {
		return err
	}
	rows = rows[:min(len(rows), redisCollectionPreviewLimit)]
	data["length"] = length
	if int64(len(rows)) < length {
		data["truncated"] = true
	}
	fields := map[string]string{}
	values := []string{}
	entries := []redisZSetEntry{}
	for _, raw := range rows {
		row := raw.preview()
		if row.ReadOnly {
			data["truncated"] = true
		}
		switch kind {
		case "hash":
			fields[row.Field] = row.Value
		case "list", "set":
			values = append(values, row.Value)
		case "zset":
			score, err := strconv.ParseFloat(row.Score, 64)
			if err != nil || math.IsInf(score, 0) {
				data["truncated"] = true
				continue
			}
			entries = append(entries, redisZSetEntry{Member: row.Value, Score: score})
		}
	}
	switch kind {
	case "hash":
		data["fields"] = fields
	case "list":
		data["items"] = values
	case "set":
		data["members"] = values
	case "zset":
		data["entries"] = entries
	}
	return nil
}
