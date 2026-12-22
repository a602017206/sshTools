package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

type analyzeInput struct {
	Text     string `json:"text"`
	Field    string `json:"field,omitempty"`
	Analyzer string `json:"analyzer,omitempty"`
}

// 诊断只读取分片和分配决策或分析文本，路径和参数由客户端固定。
func (s *elasticsearchNativeSession) diagnosticQuery(ctx context.Context, kind, index, query string) (NativeQueryResult, error) {
	client, ok := s.client.(esJSONTransport)
	if !ok {
		return NativeQueryResult{}, ErrNativeOperationUnsupported
	}
	if index != "" && (index == "." || index == ".." || strings.HasPrefix(index, "_") || len(index) > 255 ||
		strings.ContainsAny(index, "/\\*?,#%:") || strings.IndexFunc(index, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0) {
		return NativeQueryResult{}, fmt.Errorf("请选择单个有效索引")
	}
	var method, path, body, label string
	switch kind {
	case "shards":
		method, path, label = http.MethodGet, "/_cat/shards", "分片快照"
		if index != "" {
			path += "/" + url.PathEscape(index)
		}
		path += "?format=json&h=index,shard,prirep,state,docs,store,node,unassigned.reason"
	case "allocation":
		var target struct {
			Index   string `json:"index"`
			Shard   *int32 `json:"shard"`
			Primary *bool  `json:"primary"`
		}
		if index == "" || json.Unmarshal([]byte(query), &target) != nil || target.Shard == nil || *target.Shard < 0 || target.Primary == nil {
			return NativeQueryResult{}, fmt.Errorf("分配诊断需要索引、非负分片编号和主副本类型")
		}
		target.Index = index
		payload, err := json.Marshal(target)
		if err != nil {
			return NativeQueryResult{}, err
		}
		method, path, body, label = http.MethodPost, "/_cluster/allocation/explain", string(payload), "分配诊断"
	case "analyze":
		if index == "" {
			return NativeQueryResult{}, fmt.Errorf("分词测试需要指定索引")
		}
		var input analyzeInput
		if len(query) > 128<<10 || json.Unmarshal([]byte(query), &input) != nil || strings.TrimSpace(input.Text) == "" || len(input.Text) > 16<<10 {
			return NativeQueryResult{}, fmt.Errorf("请输入不超过 16 KiB 的测试文本")
		}
		input.Analyzer, input.Field = strings.TrimSpace(input.Analyzer), strings.TrimSpace(input.Field)
		if len(input.Field) > 1024 || len(input.Analyzer) > 255 || (input.Field != "" && input.Analyzer != "") {
			return NativeQueryResult{}, fmt.Errorf("请检查分析器或字段名称，二者只能指定一个")
		}
		payload, err := json.Marshal(input)
		if err != nil {
			return NativeQueryResult{}, err
		}
		method, path, body, label = http.MethodPost, "/"+url.PathEscape(index)+"/_analyze", string(payload), "分词结果"
	default:
		return NativeQueryResult{}, ErrNativeOperationUnsupported
	}
	raw, err := client.requestJSON(ctx, method, path, body)
	if err != nil {
		return NativeQueryResult{}, err
	}
	return NativeQueryResult{Summary: label, Content: string(raw)}, nil
}
