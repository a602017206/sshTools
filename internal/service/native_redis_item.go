package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

type redisItemChange struct {
	Type     string     `json:"type"`
	Action   string     `json:"action"`
	Original *redisItem `json:"original"`
	Value    *string    `json:"value"`
	Field    string     `json:"field"`
	Score    string     `json:"score"`
	Head     bool       `json:"head"`
	TTL      *int64     `json:"ttlSeconds"`
	Length   int64      `json:"length"`
}

var (
	errItemChanged = errors.New("原项或集合已变化，请刷新后重试")
	errItemExists  = errors.New("字段或成员已存在，请使用其他名称或值")
)

func (m redisItemChange) validate() error {
	switch m.Type {
	case "hash", "list", "set", "zset":
	default:
		return fmt.Errorf("不支持的集合类型")
	}
	switch m.Action {
	case "ttl":
		if m.TTL == nil || *m.TTL < 0 || *m.TTL > math.MaxInt64/int64(time.Second) {
			return fmt.Errorf("过期时间无效")
		}
		return nil
	case "up", "down":
		if m.Type != "list" {
			return fmt.Errorf("仅 List 可以移动元素")
		}
	case "add", "edit", "delete":
	default:
		return fmt.Errorf("未知的单项操作")
	}
	if m.Action != "add" && (m.Original == nil || m.Original.ReadOnly || m.Original.Index < 0) {
		return fmt.Errorf("缺少可编辑的原项")
	}
	if m.Action == "edit" || m.Action == "add" {
		if m.Value == nil || len(*m.Value) > redisItemLimit || len(m.Field) > redisItemLimit {
			return fmt.Errorf("缺少值或内容超过 256 KiB")
		}
		if m.Type == "zset" {
			score, err := strconv.ParseFloat(m.Score, 64)
			if err != nil || math.IsNaN(score) {
				return fmt.Errorf("请输入有效分数")
			}
		}
	}
	return nil
}

func (c *redisGoClient) ChangeCollection(ctx context.Context, key, payload string) (NativeMutationResult, error) {
	var m redisItemChange
	if !utf8.ValidString(payload) || json.Unmarshal([]byte(payload), &m) != nil {
		return NativeMutationResult{}, fmt.Errorf("单项操作参数无效")
	}
	if err := m.validate(); err != nil {
		return NativeMutationResult{}, err
	}
	var removed bool
	err := c.client.Watch(ctx, func(tx *redis.Tx) error {
		length, err := collectionLength(ctx, tx, m.Type, key)
		if err != nil {
			return err
		}
		if length == 0 {
			return fmt.Errorf("键已过期或不存在，请重新扫描")
		}
		if m.Type == "list" && m.Action != "add" && m.Action != "ttl" && length != m.Length {
			return errItemChanged
		}
		removed = m.Action == "delete" && length == 1
		if removed && m.Length != 1 {
			return errItemChanged
		}
		if m.Action == "ttl" {
			_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
				if *m.TTL == 0 {
					p.Persist(ctx, key)
				} else {
					p.Expire(ctx, key, time.Duration(*m.TTL)*time.Second)
				}
				return nil
			})
			return err
		}
		if m.Type == "list" {
			return m.changeList(ctx, tx, key, length)
		}
		return m.changeMember(ctx, tx, key)
	}, key)
	if errors.Is(err, redis.TxFailedErr) || errors.Is(err, redis.Nil) {
		err = errItemChanged
	}
	if err != nil {
		return NativeMutationResult{}, err
	}
	summary := map[string]string{"ttl": "过期时间已更新", "add": "已新增一项", "edit": "已保存修改", "delete": "已删除一项", "up": "已上移", "down": "已下移"}[m.Action]
	if removed {
		return NativeMutationResult{Summary: "已删除最后一项，Redis 已移除该键", Content: `{"removed":true}`}, nil
	}
	return NativeMutationResult{Summary: summary, Content: "{}"}, nil
}

// 新旧成员不同时，先加入再移除，避免唯一成员被移除时整键和 TTL 一起消失。
func (m redisItemChange) changeMember(ctx context.Context, tx *redis.Tx, key string) error {
	var old, next string
	if m.Action != "add" {
		row := m.Original
		old = row.Value
		switch m.Type {
		case "hash":
			old = row.Field
			value, err := tx.HGet(ctx, key, old).Result()
			if err != nil {
				return err
			}
			if value != row.Value {
				return errItemChanged
			}
		case "set":
			ok, err := tx.SIsMember(ctx, key, old).Result()
			if err != nil {
				return err
			}
			if !ok {
				return errItemChanged
			}
		case "zset":
			score, err := tx.ZScore(ctx, key, old).Result()
			if err != nil {
				return err
			}
			before, err := strconv.ParseFloat(row.Score, 64)
			if err != nil || before != score {
				return errItemChanged
			}
		}
	}
	if m.Action != "delete" {
		next = *m.Value
		if m.Type == "hash" {
			next = m.Field
		}
		if m.Action == "add" || next != old {
			var found bool
			var err error
			switch m.Type {
			case "hash":
				found, err = tx.HExists(ctx, key, next).Result()
			case "set":
				found, err = tx.SIsMember(ctx, key, next).Result()
			case "zset":
				_, err = tx.ZScore(ctx, key, next).Result()
				found = err == nil
				if err == redis.Nil {
					err = nil
				}
			}
			if err != nil {
				return err
			}
			if found {
				return errItemExists
			}
		}
	}
	_, err := tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
		if m.Action != "delete" {
			switch m.Type {
			case "hash":
				p.HSet(ctx, key, next, *m.Value)
			case "set":
				p.SAdd(ctx, key, next)
			case "zset":
				score, _ := strconv.ParseFloat(m.Score, 64)
				p.ZAdd(ctx, key, redis.Z{Member: next, Score: score})
			}
		}
		if m.Action == "delete" || (m.Action == "edit" && next != old) {
			switch m.Type {
			case "hash":
				p.HDel(ctx, key, old)
			case "set":
				p.SRem(ctx, key, old)
			case "zset":
				p.ZRem(ctx, key, old)
			}
		}
		return nil
	})
	return err
}

func (m redisItemChange) changeList(ctx context.Context, tx *redis.Tx, key string, length int64) error {
	var index, neighbor int64
	var adjacent string
	if m.Action != "add" {
		index = m.Original.Index
		if index >= length {
			return errItemChanged
		}
		value, err := tx.LIndex(ctx, key, index).Result()
		if err != nil {
			return err
		}
		if value != m.Original.Value {
			return errItemChanged
		}
		if m.Action == "up" || m.Action == "down" {
			neighbor = index + 1
			if m.Action == "up" {
				neighbor = index - 1
			}
			if neighbor < 0 || neighbor >= length {
				return fmt.Errorf("不能越过列表边界")
			}
			adjacent, err = tx.LIndex(ctx, key, neighbor).Result()
			if err != nil {
				return err
			}
		}
	}
	_, err := tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
		switch m.Action {
		case "add":
			if m.Head {
				p.LPush(ctx, key, *m.Value)
			} else {
				p.RPush(ctx, key, *m.Value)
			}
		case "edit":
			p.LSet(ctx, key, index, *m.Value)
		case "up", "down":
			p.LSet(ctx, key, index, adjacent)
			p.LSet(ctx, key, neighbor, m.Original.Value)
		case "delete":
			switch index {
			case 0:
				p.LPop(ctx, key)
			case length - 1:
				p.RPop(ctx, key)
			default:
				// LREM 直接按原值删除会误删靠前的重复项。
				marker := "\x00sshtools:" + rand.Text()
				p.LSet(ctx, key, index, marker)
				p.LRem(ctx, key, 1, marker)
			}
		}
		return nil
	})
	return err
}
