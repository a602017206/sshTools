package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxMessageBytes = 256 << 10
	maxPreviewBytes = 64 << 10
	maxMessageCount = 50
)

type messageRoute struct {
	Partition *int32 `json:"partition"`
	Broker    string `json:"broker"`
}

type messageRead struct {
	messageRoute
	Start   string `json:"start"`
	Offset  string `json:"offset"`
	Limit   int    `json:"limit"`
	Requeue bool   `json:"requeue"`
}

type messageWrite struct {
	messageRoute
	Key     string            `json:"key"`
	Value   string            `json:"value"`
	Tag     string            `json:"tag"`
	Headers map[string]string `json:"headers"`
}

type messageRecord struct {
	Key         string `json:"key,omitempty"`
	Value       string `json:"value"`
	ID          string `json:"id,omitempty"`
	Offset      string `json:"offset,omitempty"`
	Time        int64  `json:"time,omitempty"`
	Bytes       int    `json:"bytes"`
	Binary      bool   `json:"binary,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
	Tag         string `json:"tag,omitempty"`
	Headers     any    `json:"headers,omitempty"`
	Redelivered bool   `json:"redelivered,omitempty"`
}

func previewMessage(body []byte) messageRecord {
	record := messageRecord{Bytes: len(body), Binary: !utf8.Valid(body)}
	if len(body) > maxPreviewBytes {
		end := maxPreviewBytes
		// 截断点可能位于多字节字符内部，文本预览退回到完整字符边界。
		if !record.Binary {
			for !utf8.RuneStart(body[end]) {
				end--
			}
		}
		body = body[:end]
		record.Truncated = true
	}
	if record.Binary {
		record.Value = base64.StdEncoding.EncodeToString(body)
	} else {
		record.Value = string(body)
	}
	return record
}

type messageClient interface {
	readMessages(context.Context, string, messageRead) ([]messageRecord, error)
	sendMessage(context.Context, string, messageWrite) (string, error)
}

type messageOperations struct {
	kind   NativeDatabaseType
	client messageClient
}

func newMessageOperations(kind NativeDatabaseType, client any) messageOperations {
	transport, _ := client.(messageClient)
	return messageOperations{kind, transport}
}

func (s messageOperations) validate(parent, name string, r messageRoute) error {
	if parent != "messages" || s.client == nil {
		return ErrNativeOperationUnsupported
	}
	if strings.TrimSpace(name) == "" || len(name) > 255 || strings.ContainsRune(name, 0) {
		return fmt.Errorf("消息目标名称无效")
	}
	switch s.kind {
	case NativeDatabaseTypeRabbitMQ:
		if r.Partition != nil || r.Broker != "" {
			return fmt.Errorf("RabbitMQ 仅按队列收发")
		}
	case NativeDatabaseTypeKafka, NativeDatabaseTypeRocketMQ:
		if r.Partition == nil || *r.Partition < 0 {
			return fmt.Errorf("请选择分区或队列")
		}
		if s.kind == NativeDatabaseTypeRocketMQ && strings.TrimSpace(r.Broker) == "" {
			return fmt.Errorf("请选择 Broker")
		}
	}
	return nil
}

func (s messageOperations) ExecuteQuery(ctx context.Context, parent, name, query string) (NativeQueryResult, error) {
	var q messageRead
	if err := json.Unmarshal([]byte(query), &q); err != nil || q.Limit < 1 || q.Limit > maxMessageCount {
		return NativeQueryResult{}, fmt.Errorf("请指定 1 至 %d 条消息", maxMessageCount)
	}
	if err := s.validate(parent, name, q.messageRoute); err != nil {
		return NativeQueryResult{}, err
	}
	if s.kind == NativeDatabaseTypeRabbitMQ {
		if !q.Requeue {
			return NativeQueryResult{}, fmt.Errorf("请确认取样后重新入队")
		}
	} else {
		switch q.Start {
		case "earliest", "latest":
		case "offset":
			if _, err := strconv.ParseUint(q.Offset, 10, 63); err != nil {
				return NativeQueryResult{}, fmt.Errorf("Offset 必须为非负整数")
			}
		default:
			return NativeQueryResult{}, fmt.Errorf("请选择读取起点")
		}
	}
	rows, err := s.client.readMessages(ctx, name, q)
	if err != nil {
		return NativeQueryResult{}, err
	}
	if rows == nil {
		rows = []messageRecord{}
	}
	raw, err := json.Marshal(map[string]any{"messages": rows})
	if err != nil {
		return NativeQueryResult{}, err
	}
	return NativeQueryResult{Summary: fmt.Sprintf("读取 %d 条消息", len(rows)), Content: string(raw)}, nil
}

func (s messageOperations) MutateResource(ctx context.Context, parent, name, operation, payload string) (NativeMutationResult, error) {
	if operation != "send_message" {
		return NativeMutationResult{}, ErrNativeOperationUnsupported
	}
	var msg messageWrite
	if len(payload) > 2<<20 || json.Unmarshal([]byte(payload), &msg) != nil || msg.Value == "" || len(msg.Value) > maxMessageBytes {
		return NativeMutationResult{}, fmt.Errorf("消息体不能为空且不能超过 256 KiB")
	}
	if err := s.validate(parent, name, msg.messageRoute); err != nil {
		return NativeMutationResult{}, err
	}
	if len(msg.Key) > 1024 || len(msg.Tag) > 255 || len(msg.Headers) > 64 {
		return NativeMutationResult{}, fmt.Errorf("消息键、标签或消息头超出限制")
	}
	for k, v := range msg.Headers {
		if k == "" || len(k) > 255 || len(v) > 1024 {
			return NativeMutationResult{}, fmt.Errorf("消息头名称须为 1 至 255 字节，值最多 1024 字节")
		}
	}
	if s.kind == NativeDatabaseTypeRocketMQ && len(msg.Headers) > 0 {
		return NativeMutationResult{}, fmt.Errorf("RocketMQ 请使用 Tag")
	}
	if s.kind == NativeDatabaseTypeRabbitMQ && len(msg.Key) > 255 {
		return NativeMutationResult{}, fmt.Errorf("Message ID 最多 255 字节")
	}
	receipt, err := s.client.sendMessage(ctx, name, msg)
	if err != nil {
		return NativeMutationResult{}, err
	}
	return NativeMutationResult{Summary: "已发送 · " + receipt, Content: "{}"}, nil
}
