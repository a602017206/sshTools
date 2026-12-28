package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// 只接受单个已知键。读取和写入都限制长度，避免大对象占用整个工作区。
const maxMemcachedValue = 1 << 20

type cacheItem struct {
	Found  bool   `json:"found"`
	Value  string `json:"value"`
	Binary bool   `json:"binary"`
	Flags  uint32 `json:"flags"`
	Token  string `json:"token"`
	TTL    int    `json:"ttl"`
}

func validateCacheKey(key string) error {
	if len(key) == 0 || len(key) > 250 || !utf8.ValidString(key) || strings.IndexFunc(key, func(r rune) bool { return r <= ' ' || r == 127 }) >= 0 {
		return errors.New("键名需要 1 至 250 字节，不能包含空格和控制字符")
	}
	return nil
}

// 单次操作使用已经认证范围内的同一服务地址。连接随请求关闭，异常报文不会污染统计会话。
func (s *memcachedNativeSession) itemConnection(ctx context.Context, key string) (net.Conn, error) {
	if err := validateCacheKey(key); err != nil {
		return nil, err
	}
	c, ok := s.client.(*memcachedTCPClient)
	if !ok {
		return nil, ErrNativeOperationUnsupported
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", c.connection.RemoteAddr().String())
	if err != nil {
		return nil, err
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Second)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func cacheLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return "", err
	}
	if !bytes.HasSuffix(line, []byte("\r\n")) {
		return "", errors.New("Memcached 响应行不完整")
	}
	return string(line[:len(line)-2]), nil
}

func readCacheItem(reader *bufio.Reader, key string) (cacheItem, error) {
	line, err := cacheLine(reader)
	if err != nil || line == "END" {
		return cacheItem{}, err
	}
	parts := strings.Fields(line)
	if len(parts) != 5 || parts[0] != "VALUE" || parts[1] != key {
		return cacheItem{}, errors.New("Memcached 未返回预期的键值")
	}
	flags, flagErr := strconv.ParseUint(parts[2], 10, 32)
	n, sizeErr := strconv.Atoi(parts[3])
	_, tokenErr := strconv.ParseUint(parts[4], 10, 64)
	if flagErr != nil || tokenErr != nil || sizeErr != nil || n < 0 || n > maxMemcachedValue {
		return cacheItem{}, errors.New("Memcached 元数据异常或值超过 1 MiB")
	}
	data := make([]byte, n+2)
	if _, err = io.ReadFull(reader, data); err != nil {
		return cacheItem{}, err
	}
	if tail, err := cacheLine(reader); err != nil || tail != "END" || string(data[n:]) != "\r\n" {
		return cacheItem{}, errors.New("Memcached 值不完整")
	}
	item := cacheItem{Found: true, Flags: uint32(flags), Token: parts[4], Value: string(data[:n])}
	if !utf8.Valid(data[:n]) || bytes.IndexByte(data[:n], 0) >= 0 {
		item.Binary = true
		item.Value = base64.StdEncoding.EncodeToString(data[:n])
	}
	return item, nil
}

// ExecuteQuery 以 gets 读取缓存和 CAS 令牌。未命中与空字符串分开返回。
func (s *memcachedNativeSession) ExecuteQuery(ctx context.Context, _, key, query string) (NativeQueryResult, error) {
	if query != "gets" {
		return NativeQueryResult{}, ErrNativeOperationUnsupported
	}
	conn, err := s.itemConnection(ctx, key)
	if err != nil {
		return NativeQueryResult{}, err
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(conn, "gets %s\r\n", key); err != nil {
		return NativeQueryResult{}, err
	}
	item, err := readCacheItem(bufio.NewReader(conn), key)
	if err != nil {
		return NativeQueryResult{}, err
	}
	data, err := json.Marshal(item)
	return NativeQueryResult{Content: string(data)}, err
}

func cacheWriteRequest(key, operation, payload string) (string, error) {
	if err := validateCacheKey(key); err != nil {
		return "", err
	}
	if operation == "delete" {
		return "delete " + key + "\r\n", nil
	}
	if operation != "add" && operation != "cas" {
		return "", ErrNativeOperationUnsupported
	}
	var item cacheItem
	if err := json.Unmarshal([]byte(payload), &item); err != nil || item.Binary || len(item.Value) > maxMemcachedValue ||
		item.TTL < 0 || item.TTL > 2592000 || strings.IndexByte(item.Value, 0) >= 0 {
		return "", errors.New("仅支持 1 MiB 内的文本，过期时间为 0 至 2592000 秒")
	}
	token := ""
	if operation == "cas" {
		value, err := strconv.ParseUint(item.Token, 10, 64)
		if err != nil || value == 0 {
			return "", errors.New("需要有效的 CAS 版本，请重新读取")
		}
		token = " " + strconv.FormatUint(value, 10)
	}
	return fmt.Sprintf("%s %s %d %d %d%s\r\n%s\r\n", operation, key, item.Flags, item.TTL, len(item.Value), token, item.Value), nil
}

// MutateResource 新增禁止覆盖，修改要求原版本。删除按键执行，调用方须单独确认。
func (s *memcachedNativeSession) MutateResource(ctx context.Context, _, key, operation, payload string) (NativeMutationResult, error) {
	request, err := cacheWriteRequest(key, operation, payload)
	if err != nil {
		return NativeMutationResult{}, err
	}
	conn, err := s.itemConnection(ctx, key)
	if err != nil {
		return NativeMutationResult{}, err
	}
	defer conn.Close()
	if _, err = io.WriteString(conn, request); err != nil {
		return NativeMutationResult{}, err
	}
	line, err := cacheLine(bufio.NewReader(conn))
	if err != nil {
		return NativeMutationResult{}, err
	}
	switch line {
	case "STORED":
		return NativeMutationResult{Summary: "缓存已保存"}, nil
	case "DELETED":
		return NativeMutationResult{Summary: "缓存已删除"}, nil
	case "NOT_STORED", "EXISTS", "NOT_FOUND":
		return NativeMutationResult{}, errors.New("键已存在、已过期或版本已变化，请重新读取后再操作")
	default:
		return NativeMutationResult{}, fmt.Errorf("Memcached 写入未确认: %s", line)
	}
}
