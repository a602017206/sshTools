package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

const templateLimit = 4 << 20

func templatePath(kind, name string) (string, error) {
	switch kind {
	case "index_template", "component_template", "template":
	default:
		return "", fmt.Errorf("不支持的模板类型")
	}
	path := "/_" + kind
	if name == "" {
		return path, nil
	}
	if name == "." || name == ".." || strings.HasPrefix(name, "_") || strings.ContainsAny(name, "/\\*?,#%") ||
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", fmt.Errorf("模板名称无效，请使用单个名称")
	}
	return path + "/" + url.PathEscape(name), nil
}

func validateTemplateBody(kind, body string) error {
	if len(body) > templateLimit {
		return fmt.Errorf("模板定义超过 4 MiB")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &obj); err != nil || obj == nil {
		return fmt.Errorf("模板定义必须为 JSON 对象")
	}
	if kind == "component_template" {
		var template map[string]json.RawMessage
		if json.Unmarshal(obj["template"], &template) != nil || template == nil {
			return fmt.Errorf("组件模板需要 template 对象")
		}
	} else {
		var patterns []string
		if json.Unmarshal(obj["index_patterns"], &patterns) != nil || len(patterns) == 0 {
			return fmt.Errorf("请填写 index_patterns 数组")
		}
		for _, pattern := range patterns {
			if strings.TrimSpace(pattern) == "" {
				return fmt.Errorf("索引模式不能为空")
			}
		}
	}
	return nil
}

func (s *elasticsearchNativeSession) templateQuery(ctx context.Context, kind, name, query string) (NativeQueryResult, error) {
	client, ok := s.client.(esJSONTransport)
	if !ok {
		return NativeQueryResult{}, ErrNativeOperationUnsupported
	}
	if kind == "simulate_index_template" {
		if err := validateTemplateBody("index_template", query); err != nil {
			return NativeQueryResult{}, err
		}
		raw, err := client.requestJSON(ctx, http.MethodPost, "/_index_template/_simulate", query)
		return NativeQueryResult{Summary: "模拟结果", Content: string(raw)}, err
	}
	path, err := templatePath(kind, name)
	if err != nil {
		return NativeQueryResult{}, err
	}
	if name == "" {
		// 列表只取摘要，编辑时再按名称读取完整定义。
		switch kind {
		case "index_template":
			path += "?filter_path=index_templates.name,index_templates.index_template.index_patterns,index_templates.index_template.priority,index_templates.index_template.version"
		case "component_template":
			path += "?filter_path=component_templates.name,component_templates.component_template.version"
		case "template":
			path += "?filter_path=*.index_patterns,*.order,*.version"
		}
	}
	raw, err := client.requestJSON(ctx, http.MethodGet, path, "")
	if err != nil {
		return NativeQueryResult{}, err
	}
	if name == "" {
		return NativeQueryResult{Summary: "模板列表", Content: string(raw)}, nil
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(raw, &result); err != nil {
		return NativeQueryResult{}, err
	}
	definition := result[name]
	if kind != "template" {
		var items []map[string]json.RawMessage
		if err := json.Unmarshal(result[kind+"s"], &items); err != nil {
			return NativeQueryResult{}, fmt.Errorf("无法解析模板列表: %w", err)
		}
		definition = nil
		for _, item := range items {
			var key string
			if json.Unmarshal(item["name"], &key) == nil && key == name {
				definition = item[kind]
				break
			}
		}
	}
	var formatted bytes.Buffer
	if len(definition) == 0 || json.Indent(&formatted, definition, "", "  ") != nil {
		return NativeQueryResult{}, fmt.Errorf("未找到模板 %s 的完整定义", name)
	}
	return NativeQueryResult{Summary: name, Content: formatted.String()}, nil
}

func (s *elasticsearchNativeSession) putTemplate(ctx context.Context, kind, name, operation, body string) (NativeMutationResult, error) {
	client, ok := s.client.(esJSONTransport)
	if !ok {
		return NativeMutationResult{}, ErrNativeOperationUnsupported
	}
	if name == "" {
		return NativeMutationResult{}, fmt.Errorf("模板名称不能为空")
	}
	path, err := templatePath(kind, name)
	if err != nil {
		return NativeMutationResult{}, err
	}
	if err := validateTemplateBody(kind, body); err != nil {
		return NativeMutationResult{}, err
	}
	if operation == "create_template" {
		path += "?create=true"
	}
	raw, err := client.requestJSON(ctx, http.MethodPut, path, body)
	if err != nil {
		return NativeMutationResult{}, err
	}
	var reply struct {
		Acknowledged bool `json:"acknowledged"`
	}
	if json.Unmarshal(raw, &reply) != nil || !reply.Acknowledged {
		return NativeMutationResult{}, fmt.Errorf("集群未确认保存，请刷新后核对模板 %s", name)
	}
	return NativeMutationResult{Summary: "模板已保存 · " + name, Content: string(raw)}, nil
}
