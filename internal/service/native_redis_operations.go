package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisCollectionPreviewLimit = 50

type redisSetPayload struct {
	Value      string `json:"value"`
	TTLSeconds *int64 `json:"ttlSeconds"`
}

type redisSavePayload struct {
	Existing   bool              `json:"existing"`
	KeepTTL    bool              `json:"keepTTL"`
	Type       string            `json:"type"`
	Value      string            `json:"value"`
	Fields     map[string]string `json:"fields"`
	Items      []string          `json:"items"`
	Members    []string          `json:"members"`
	Entries    []redisZSetEntry  `json:"entries"`
	TTLSeconds *int64            `json:"ttlSeconds"`
}

type redisZSetEntry struct {
	Member string  `json:"member"`
	Score  float64 `json:"score"`
}

type redisDeleteKeysPayload struct {
	Keys []string `json:"keys"`
}

type redisQueryEnvelope struct {
	Group    string `json:"group"`
	Consumer string `json:"consumer"`
	ID       string `json:"id"`
	Oldest   bool   `json:"oldest"`
	Type     string `json:"type"`
	Search   string `json:"search"`
	Mode     string `json:"mode"`
	Command  string `json:"command"`
	Pattern  string `json:"pattern"`
	Cursor   string `json:"cursor"`
	Count    int    `json:"count"`
	ReadOnly *bool  `json:"readOnly"`
}

var redisCLIDeniedPrefixes = []string{
	"FLUSH", "DEBUG", "CONFIG", "SHUTDOWN", "SLAVEOF", "REPLICAOF", "MIGRATE", "CLUSTER", "MODULE", "SCRIPT", "ACL",
}

var redisCLIReadCommands = map[string]struct{}{
	"GET": {}, "MGET": {}, "STRLEN": {}, "TTL": {}, "PTTL": {}, "TYPE": {}, "EXISTS": {}, "SCAN": {},
	"HGET": {}, "HGETALL": {}, "HKEYS": {}, "HVALS": {}, "HLEN": {}, "HEXISTS": {},
	"LRANGE": {}, "LLEN": {}, "LINDEX": {},
	"SMEMBERS": {}, "SCARD": {}, "SISMEMBER": {}, "SSCAN": {},
	"ZRANGE": {}, "ZRANGEBYSCORE": {}, "ZCARD": {}, "ZSCORE": {}, "ZSCAN": {},
	"DBSIZE": {}, "INFO": {}, "PING": {}, "ECHO": {}, "KEYS": {}, "OBJECT": {}, "MEMORY": {},
	"GETRANGE": {}, "DUMP": {}, "HMGET": {}, "HSCAN": {}, "ZRANK": {}, "ZREVRANGE": {},
	"XLEN": {}, "XRANGE": {}, "XREVRANGE": {}, "XPENDING": {}, "XINFO": {},
	"JSON.GET": {}, "JSON.TYPE": {}, "TIME": {},
}

func (s *redisNativeSession) MutateResource(ctx context.Context, parent, name, operation, payload string) (NativeMutationResult, error) {
	client, cleanup, err := s.redisClientFor(ctx, parent)
	if err != nil {
		return NativeMutationResult{}, err
	}
	defer cleanup()
	switch strings.TrimSpace(operation) {
	case "stream":
		return client.ChangeStream(ctx, name, payload)
	case "collection_item":
		return client.ChangeCollection(ctx, name, payload)
	case "set":
		return client.SetKey(ctx, name, payload)
	case "save", "create_key":
		if strings.TrimSpace(name) == "" {
			return NativeMutationResult{}, fmt.Errorf("键名不能为空")
		}
		return client.SaveKeyValue(ctx, name, payload, strings.TrimSpace(operation) == "create_key")
	case "delete":
		return client.DeleteKey(ctx, name)
	case "delete_keys":
		keys, parseErr := parseRedisDeleteKeysPayload(payload, name)
		if parseErr != nil {
			return NativeMutationResult{}, parseErr
		}
		return client.DeleteKeys(ctx, keys)
	default:
		return NativeMutationResult{}, fmt.Errorf("不支持的 Redis 操作: %s", operation)
	}
}

func parseRedisDeleteKeysPayload(payload, fallbackName string) ([]string, error) {
	payload = strings.TrimSpace(payload)
	keys := make([]string, 0)
	if payload != "" && payload != "{}" {
		var parsed redisDeleteKeysPayload
		if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
			return nil, fmt.Errorf("delete_keys payload 必须是合法 JSON: %w", err)
		}
		keys = append(keys, parsed.Keys...)
	}
	if fallbackName != "" {
		keys = append(keys, fallbackName)
	}
	unique := make([]string, 0, len(keys))
	seen := map[string]struct{}{}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, key)
	}
	if len(unique) == 0 {
		return nil, fmt.Errorf("delete_keys 需要至少一个键名")
	}
	if len(unique) > redisBatchDeleteLimit {
		return nil, fmt.Errorf("单次最多删除 %d 个键", redisBatchDeleteLimit)
	}
	return unique, nil
}

func (s *redisNativeSession) ExecuteQuery(ctx context.Context, parent, name, query string) (NativeQueryResult, error) {
	client, cleanup, err := s.redisClientFor(ctx, parent)
	if err != nil {
		return NativeQueryResult{}, err
	}
	defer cleanup()
	envelope, command, err := parseRedisQuery(query)
	if err != nil {
		return NativeQueryResult{}, err
	}
	mode := strings.ToLower(strings.TrimSpace(envelope.Mode))
	if mode == "stream" {
		return client.StreamQuery(ctx, name, envelope)
	}
	if mode == "collection" {
		return client.CollectionPage(ctx, name, envelope)
	}
	if mode == "scan" || (mode == "" && envelope.Pattern != "" && command == "") {
		page, pageErr := s.ListSecondaryResourcesPage(ctx, parent, envelope.Pattern, envelope.Cursor, envelope.Count)
		if pageErr != nil {
			return NativeQueryResult{}, pageErr
		}
		content, marshalErr := json.Marshal(page)
		if marshalErr != nil {
			return NativeQueryResult{}, marshalErr
		}
		return NativeQueryResult{
			Summary: fmt.Sprintf("SCAN 返回 %d 个键", len(page.Items)),
			Content: string(content),
		}, nil
	}
	args, parseErr := tokenizeRedisCLI(command)
	if parseErr != nil {
		return NativeQueryResult{}, parseErr
	}
	readOnlyOnly := envelope.ReadOnly != nil && *envelope.ReadOnly
	if err := validateRedisCLI(args, readOnlyOnly); err != nil {
		return NativeQueryResult{}, err
	}
	return client.DoCommand(ctx, args)
}

func parseRedisQuery(query string) (redisQueryEnvelope, string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return redisQueryEnvelope{}, "", fmt.Errorf("Redis 查询不能为空")
	}
	if strings.HasPrefix(query, "{") {
		var envelope redisQueryEnvelope
		if err := json.Unmarshal([]byte(query), &envelope); err != nil {
			return redisQueryEnvelope{}, "", fmt.Errorf("Redis 查询 JSON 无效: %w", err)
		}
		command := strings.TrimSpace(envelope.Command)
		if command == "" && strings.EqualFold(envelope.Mode, "cli") {
			return envelope, "", fmt.Errorf("CLI 模式需要 command")
		}
		return envelope, command, nil
	}
	return redisQueryEnvelope{Mode: "cli"}, query, nil
}

func tokenizeRedisCLI(command string) ([]any, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil, fmt.Errorf("Redis 命令不能为空")
	}
	if strings.ContainsAny(command, "\r\n") {
		return nil, fmt.Errorf("每次只能提交一行 Redis 命令")
	}
	var args []any
	for len(command) > 0 {
		var word strings.Builder
		quote := byte(0)
		if command[0] == '\'' || command[0] == '"' {
			quote = command[0]
			command = command[1:]
		}
		for len(command) > 0 {
			remaining := command
			c := command[0]
			command = command[1:]
			if quote != 0 && c == quote {
				if len(command) > 0 && command[0] != ' ' && command[0] != '\t' {
					return nil, fmt.Errorf("引号后需要空格")
				}
				quote = 0
				break
			}
			if quote == 0 && (c == ' ' || c == '\t') {
				break
			}
			// 单引号中的 JSON 保留原始反斜杠，双引号支持转义字符。
			if c == '\\' && len(command) > 0 {
				next := command[0]
				if quote == '"' {
					r, multi, tail, err := strconv.UnquoteChar(remaining, '"')
					if err != nil {
						return nil, fmt.Errorf("无效的双引号转义")
					}
					if multi {
						word.WriteRune(r)
					} else {
						word.WriteByte(byte(r))
					}
					command = tail
					continue
				}
				if (quote == '\'' && next == '\'') || (quote == 0 && (next == ' ' || next == '\t')) {
					c = next
					command = command[1:]
				}
			}
			word.WriteByte(c)
		}
		if quote != 0 {
			return nil, fmt.Errorf("Redis 参数引号未闭合")
		}
		args = append(args, word.String())
		command = strings.TrimLeft(command, " \t")
	}
	if args[0] == "" {
		return nil, fmt.Errorf("Redis 命令不能为空")
	}
	return args, nil
}

func validateRedisCLI(args []any, readOnlyOnly bool) error {
	if len(args) == 0 {
		return fmt.Errorf("Redis 命令不能为空")
	}
	cmd := strings.ToUpper(fmt.Sprint(args[0]))
	for _, prefix := range redisCLIDeniedPrefixes {
		if strings.HasPrefix(cmd, prefix) {
			return fmt.Errorf("拒绝执行危险 Redis 命令: %s", cmd)
		}
	}
	// 各条命令可能使用不同的池连接，不允许改变连接状态。
	switch cmd {
	case "SELECT", "AUTH", "HELLO", "RESET", "QUIT", "MULTI", "EXEC", "DISCARD", "WATCH", "UNWATCH", "MONITOR", "SUBSCRIBE", "PSUBSCRIBE", "SSUBSCRIBE", "READONLY", "READWRITE", "ASKING", "CLIENT":
		return fmt.Errorf("CLI 不支持改变连接状态的命令 %s，请通过连接设置或逻辑库选择器操作", cmd)
	}
	if readOnlyOnly && cmd == "MEMORY" && len(args) > 1 && strings.EqualFold(fmt.Sprint(args[1]), "PURGE") {
		return fmt.Errorf("只读模式下不允许命令: MEMORY PURGE")
	}
	if readOnlyOnly {
		if _, ok := redisCLIReadCommands[cmd]; !ok {
			return fmt.Errorf("只读模式下不允许命令: %s", cmd)
		}
	}
	return nil
}

func parseRedisSetPayload(payload string) (redisSetPayload, error) {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return redisSetPayload{}, fmt.Errorf("set 操作 payload 不能为空")
	}
	var parsed redisSetPayload
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return redisSetPayload{}, fmt.Errorf("set payload 必须是合法 JSON: %w", err)
	}
	return parsed, nil
}

func (c *redisGoClient) SetKey(ctx context.Context, name, payload string) (NativeMutationResult, error) {
	parsed, err := parseRedisSetPayload(payload)
	if err != nil {
		return NativeMutationResult{}, err
	}
	ttl := time.Duration(0)
	if parsed.TTLSeconds != nil {
		if *parsed.TTLSeconds < 0 {
			return NativeMutationResult{}, fmt.Errorf("ttlSeconds 不能为负数")
		}
		if *parsed.TTLSeconds > 0 {
			ttl = time.Duration(*parsed.TTLSeconds) * time.Second
		}
	}
	if err := c.client.Set(ctx, name, parsed.Value, ttl).Err(); err != nil {
		return NativeMutationResult{}, err
	}
	summary := "键值已保存"
	if ttl > 0 {
		summary = fmt.Sprintf("键值已保存，TTL %d 秒", int64(ttl.Seconds()))
	}
	return NativeMutationResult{Summary: summary}, nil
}

func (c *redisGoClient) DeleteKey(ctx context.Context, name string) (NativeMutationResult, error) {
	deleted, err := c.client.Del(ctx, name).Result()
	if err != nil {
		return NativeMutationResult{}, err
	}
	return NativeMutationResult{Summary: fmt.Sprintf("已删除 %d 个键", deleted)}, nil
}

func (c *redisGoClient) DeleteKeys(ctx context.Context, keys []string) (NativeMutationResult, error) {
	if len(keys) == 0 {
		return NativeMutationResult{}, fmt.Errorf("没有可删除的键")
	}
	deleted, err := c.client.Del(ctx, keys...).Result()
	if err != nil {
		return NativeMutationResult{}, err
	}
	return NativeMutationResult{Summary: fmt.Sprintf("已删除 %d 个键", deleted)}, nil
}

func (c *redisGoClient) DoCommand(ctx context.Context, args []any) (NativeQueryResult, error) {
	raw, err := c.client.Do(ctx, args...).Result()
	if err != nil && err != redis.Nil {
		return NativeQueryResult{}, err
	}
	content, marshalErr := json.Marshal(map[string]any{
		"command": args,
		"result":  redisCommandResult(raw),
	})
	if marshalErr != nil {
		return NativeQueryResult{}, marshalErr
	}
	return NativeQueryResult{
		Summary: fmt.Sprintf("已执行 %s", strings.ToUpper(fmt.Sprint(args[0]))),
		Content: string(content),
	}, nil
}

func redisCommandResult(value any) any {
	switch typed := value.(type) {
	case map[any]any:
		out := make(map[string]any, len(typed))
		for k, item := range typed {
			out[fmt.Sprint(k)] = redisCommandResult(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = redisCommandResult(item)
		}
		return out
	case []byte:
		return string(typed)
	default:
		return typed
	}
}

func parseRedisSavePayload(payload string) (redisSavePayload, error) {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return redisSavePayload{}, fmt.Errorf("save 操作 payload 不能为空")
	}
	var parsed redisSavePayload
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return redisSavePayload{}, fmt.Errorf("save payload 必须是合法 JSON: %w", err)
	}
	parsed.Type = strings.TrimSpace(parsed.Type)
	if parsed.Type == "" {
		return redisSavePayload{}, fmt.Errorf("save payload 缺少 type")
	}
	if parsed.Type == "json" && !json.Valid([]byte(parsed.Value)) {
		return redisSavePayload{}, fmt.Errorf("内容不是合法的 JSON")
	}
	return parsed, nil
}

func (c *redisGoClient) SaveKeyValue(ctx context.Context, name, payload string, createOnly bool) (NativeMutationResult, error) {
	parsed, err := parseRedisSavePayload(payload)
	if err != nil {
		return NativeMutationResult{}, err
	}
	if createOnly {
		err = c.createRedisValue(ctx, name, parsed)
	} else if parsed.Type == "json" {
		// 直接交给 RedisJSON 解析，无需经由 float64 转换。
		err = c.client.JSONSetMode(ctx, name, ".", parsed.Value, "XX").Err()
	} else if parsed.Type == "string" && parsed.Existing {
		args := redis.SetArgs{Mode: "XX", KeepTTL: parsed.KeepTTL}
		if !args.KeepTTL {
			args.TTL = redisDuration(parsed.TTLSeconds)
		}
		err = c.client.SetArgs(ctx, name, parsed.Value, args).Err()
	} else {
		err = c.saveRedisValue(ctx, name, parsed)
	}
	if err == redis.Nil {
		return NativeMutationResult{}, fmt.Errorf("键已过期或不存在，请重新扫描")
	}
	if err != nil {
		return NativeMutationResult{}, err
	}
	return NativeMutationResult{Summary: fmt.Sprintf("%s 键已保存", parsed.Type)}, nil
}

// 新建键不能复用编辑时的覆盖逻辑。并发创建冲突时保留先写入的值和 TTL。
func (c *redisGoClient) createRedisValue(ctx context.Context, name string, value redisSavePayload) error {
	conflict := fmt.Errorf("键已存在，请使用其他键名")
	if value.Type == "string" {
		created, err := c.client.SetNX(ctx, name, value.Value, redisDuration(value.TTLSeconds)).Result()
		if err == nil && !created {
			return conflict
		}
		return err
	}
	err := c.client.Watch(ctx, func(tx *redis.Tx) error {
		exists, err := tx.Exists(ctx, name).Result()
		if err != nil {
			return err
		}
		if exists != 0 {
			return conflict
		}
		_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
			return writeRedisValue(ctx, p, name, value)
		})
		return err
	}, name)
	if err == redis.TxFailedErr {
		return conflict
	}
	return err
}

func (c *redisGoClient) saveRedisValue(ctx context.Context, name string, parsed redisSavePayload) error {
	pipe := c.client.Pipeline()
	if parsed.Type != "string" {
		pipe.Del(ctx, name)
	}
	if err := writeRedisValue(ctx, pipe, name, parsed); err != nil {
		return err
	}
	_, err := pipe.Exec(ctx)
	return err
}

var errEmptyRedisCollection = fmt.Errorf("请至少填写一个有效的集合项")

func writeRedisValue(ctx context.Context, pipe redis.Pipeliner, name string, parsed redisSavePayload) error {
	switch parsed.Type {
	case "string":
		pipe.Set(ctx, name, parsed.Value, redisDuration(parsed.TTLSeconds))
	case "hash":
		if len(parsed.Fields) == 0 {
			return errEmptyRedisCollection
		}
		pipe.HSet(ctx, name, parsed.Fields)
	case "list":
		if len(parsed.Items) == 0 {
			return errEmptyRedisCollection
		}
		pipe.RPush(ctx, name, redisStringArgs(parsed.Items)...)
	case "set":
		if len(parsed.Members) == 0 {
			return errEmptyRedisCollection
		}
		pipe.SAdd(ctx, name, redisStringArgs(parsed.Members)...)
	case "zset":
		members := redisZSetMembers(parsed.Entries)
		if len(members) == 0 {
			return errEmptyRedisCollection
		}
		pipe.ZAdd(ctx, name, members...)
	default:
		return fmt.Errorf("不支持的 Redis 类型: %s", parsed.Type)
	}
	if parsed.Type != "string" && parsed.TTLSeconds != nil && *parsed.TTLSeconds > 0 {
		pipe.Expire(ctx, name, redisDuration(parsed.TTLSeconds))
	}
	return nil
}

func redisZSetMembers(entries []redisZSetEntry) []redis.Z {
	members := make([]redis.Z, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry.Member) != "" {
			members = append(members, redis.Z{Score: entry.Score, Member: entry.Member})
		}
	}
	return members
}

func redisDuration(ttlSeconds *int64) time.Duration {
	if ttlSeconds == nil || *ttlSeconds <= 0 {
		return 0
	}
	return time.Duration(*ttlSeconds) * time.Second
}

func redisStringArgs(values []string) []any {
	args := make([]any, len(values))
	for index, value := range values {
		args[index] = value
	}
	return args
}

func (c *redisGoClient) readKeyPreview(ctx context.Context, kind, name string, data map[string]any) error {
	switch kind {
	case "string", "json":
		return c.readStringPreview(ctx, kind, name, data)
	case "stream":
		length, err := c.client.XLen(ctx, name).Result()
		data["length"] = length
		return err
	case "hash", "list", "set", "zset":
		return c.collectionPreview(ctx, kind, name, data)
	default:
		data["unsupportedPreview"] = true
	}
	return nil
}

func (c *redisGoClient) readStringPreview(ctx context.Context, kind, name string, data map[string]any) error {
	var value string
	var err error
	if kind == "json" {
		value, err = c.client.JSONGet(ctx, name).Result()
	} else {
		value, err = c.client.Get(ctx, name).Result()
	}
	if err != nil {
		return err
	}
	setRedisStringPreview(data, kind, value)
	return nil
}

func setRedisStringPreview(data map[string]any, kind, value string) {
	data["length"] = len(value)
	limit := redisPreviewLimit
	const jsonLimit = 256 << 10
	if kind == "json" || (len(value) > limit && len(value) <= jsonLimit && json.Valid([]byte(value))) {
		limit = jsonLimit
	}
	if len(value) > limit {
		value = value[:limit]
		data["truncated"] = true
	}
	data["value"] = value
}

func redisKeySummary(kind string, ttl time.Duration) string {
	if ttl == -1 {
		return fmt.Sprintf("%s · 永不过期", kind)
	}
	if ttl == -2 {
		return fmt.Sprintf("%s · 已不存在", kind)
	}
	return fmt.Sprintf("%s · %d 秒后过期", kind, ttlSeconds(ttl))
}
