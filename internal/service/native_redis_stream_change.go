package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

type streamChange struct {
	Action   string        `json:"action"`
	ID       string        `json:"id"`
	Group    string        `json:"group"`
	Consumer string        `json:"consumer"`
	Target   string        `json:"target"`
	MinIdle  int64         `json:"minIdle"`
	Fields   []streamField `json:"fields"`
	TTL      int64         `json:"ttlSeconds"`
}

func (m streamChange) validate() error {
	switch m.Action {
	case "create", "add":
		if m.ID != "*" && !validStreamID(m.ID) {
			return fmt.Errorf("消息 ID 应为 * 或 毫秒值-序号")
		}
		if len(m.Fields) == 0 || len(m.Fields) > 1000 {
			return fmt.Errorf("请提供 1 到 1000 个字段")
		}
		size := 0
		for _, f := range m.Fields {
			size += len(f.Name) + len(f.Value)
			if f.Truncated || f.Name == "" || len(f.Name) > redisItemLimit || len(f.Value) > redisItemLimit || size > 2<<20 {
				return fmt.Errorf("字段名不能为空，单项最多 256 KiB，整条消息最多 2 MiB，不能使用截断预览")
			}
		}
		if m.TTL < 0 || m.TTL > math.MaxInt64/int64(time.Second) {
			return fmt.Errorf("过期时间无效")
		}
		return nil
	case "delete":
		if !validStreamID(m.ID) {
			return fmt.Errorf("消息 ID 无效")
		}
		return nil
	case "create_group", "set_id":
		if m.ID != "$" && !validStreamID(m.ID) {
			return fmt.Errorf("投递位置应为 $ 或 毫秒值-序号")
		}
	case "destroy_group":
	case "create_consumer", "delete_consumer", "ack", "claim":
		if m.Consumer == "" {
			return fmt.Errorf("消费者不能为空")
		}
		if (m.Action == "ack" || m.Action == "claim") && !validStreamID(m.ID) {
			return fmt.Errorf("消息 ID 无效")
		}
		if m.Action == "claim" && (m.Target == "" || m.Consumer == m.Target || m.MinIdle < 0 || m.MinIdle > math.MaxInt64/int64(time.Millisecond)) {
			return fmt.Errorf("请选择其他消费者并填写有效的最短空闲时间")
		}
	default:
		return fmt.Errorf("未知的 Stream 操作")
	}
	if m.Group == "" {
		return fmt.Errorf("消费组不能为空")
	}
	return nil
}

// 用单个脚本完成归属检查和写入，防止界面打开后消息被其他消费者接走。
// 参数始终通过 ARGV 传递。消费管理权限不足时不回退到无保护的删除或确认。
const streamPendingChange = `
local key, group, consumer, action, id = KEYS[1], ARGV[1], ARGV[2], ARGV[3], ARGV[4]
if action == 'delete_consumer' then
  if #redis.call('XPENDING', key, group, '-', '+', 1, consumer) > 0 then
    return redis.error_reply('该消费者仍有待确认消息，请先确认或转交')
  end
  redis.call('XGROUP', 'DELCONSUMER', key, group, consumer)
  return 1
end
local pending = redis.call('XPENDING', key, group, id, id, 1)
if #pending == 0 or pending[1][2] ~= consumer then
  return redis.error_reply('消息已确认或归属已变化，请刷新')
end
if action == 'ack' then
  return redis.call('XACK', key, group, id)
end
if #redis.call('XRANGE', key, id, id, 'COUNT', 1) == 0 then
  return redis.error_reply('消息正文已删除，不能转交')
end
return #redis.call('XCLAIM', key, group, ARGV[5], ARGV[6], id, 'JUSTID')
`

func (c *redisGoClient) appendStream(ctx context.Context, key string, m streamChange) (string, error) {
	values := make([]any, 0, len(m.Fields)*2)
	for _, f := range m.Fields {
		values = append(values, f.Name, f.Value)
	}
	args := &redis.XAddArgs{Stream: key, ID: m.ID, Values: values}
	if m.Action == "add" {
		args.NoMkStream = true
		id, err := c.client.XAdd(ctx, args).Result()
		if err == redis.Nil {
			return "", fmt.Errorf("Stream 已不存在，请重新扫描")
		}
		return id, err
	}
	var added *redis.StringCmd
	err := c.client.Watch(ctx, func(tx *redis.Tx) error {
		exists, err := tx.Exists(ctx, key).Result()
		if err != nil {
			return err
		}
		if exists != 0 {
			return fmt.Errorf("键已存在，请使用其他键名")
		}
		_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
			added = p.XAdd(ctx, args)
			if m.TTL > 0 {
				p.Expire(ctx, key, time.Duration(m.TTL)*time.Second)
			}
			return nil
		})
		return err
	}, key)
	if err != nil {
		return "", err
	}
	return added.Result()
}

func (c *redisGoClient) ChangeStream(ctx context.Context, key, payload string) (NativeMutationResult, error) {
	var m streamChange
	if key == "" || !utf8.ValidString(payload) || json.Unmarshal([]byte(payload), &m) != nil {
		return NativeMutationResult{}, fmt.Errorf("Stream 操作参数无效")
	}
	if err := m.validate(); err != nil {
		return NativeMutationResult{}, err
	}
	var err error
	var count int64
	var summary string
	switch m.Action {
	case "add", "create":
		id, err := c.appendStream(ctx, key, m)
		if err != nil {
			return NativeMutationResult{}, err
		}
		data, _ := json.Marshal(map[string]string{"id": id})
		return NativeMutationResult{Summary: "已写入消息 " + id, Content: string(data)}, nil
	case "delete":
		count, err = c.client.XDel(ctx, key, m.ID).Result()
		summary = "已删除消息 " + m.ID
	case "create_group":
		err = c.client.XGroupCreate(ctx, key, m.Group, m.ID).Err()
		summary = "已创建消费组 " + m.Group
	case "set_id":
		err = c.client.XGroupSetID(ctx, key, m.Group, m.ID).Err()
		summary = "已更新消费组投递位置"
	case "destroy_group":
		count, err = c.client.XGroupDestroy(ctx, key, m.Group).Result()
		summary = "已删除消费组 " + m.Group
	case "create_consumer":
		count, err = c.client.XGroupCreateConsumer(ctx, key, m.Group, m.Consumer).Result()
		if err == nil && count == 0 {
			return NativeMutationResult{}, fmt.Errorf("消费者已存在")
		}
		summary = "已创建消费者 " + m.Consumer
	case "delete_consumer", "ack", "claim":
		count, err = c.client.Eval(ctx, streamPendingChange, []string{key}, m.Group, m.Consumer, m.Action, m.ID, m.Target, m.MinIdle).Int64()
		summary = map[string]string{"delete_consumer": "已删除消费者 " + m.Consumer, "ack": "已确认消息 " + m.ID, "claim": "已将消息转交给 " + m.Target}[m.Action]
		if err == nil && m.Action == "claim" && count == 0 {
			return NativeMutationResult{}, fmt.Errorf("未转交消息，请检查空闲时间或刷新列表")
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "NOPERM") {
			return NativeMutationResult{}, fmt.Errorf("没有执行此 Stream 操作的权限：%w", err)
		}
		return NativeMutationResult{}, err
	}
	if count == 0 && (m.Action == "delete" || m.Action == "destroy_group" || m.Action == "ack") {
		return NativeMutationResult{}, fmt.Errorf("目标已不存在，请刷新")
	}
	return NativeMutationResult{Summary: summary, Content: "{}"}, nil
}
