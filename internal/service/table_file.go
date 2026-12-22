package service

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

type TableFile struct {
	Columns []string    `json:"columns"`
	Rows    [][]*string `json:"rows"`
}

func (f TableFile) validate() error {
	if len(f.Columns) == 0 || len(f.Columns) > 1024 {
		return fmt.Errorf("需要 1 至 1024 个字段")
	}
	seen := map[string]bool{}
	for _, name := range f.Columns {
		if strings.TrimSpace(name) == "" || seen[name] {
			return fmt.Errorf("字段名为空或重复: %q", name)
		}
		seen[name] = true
	}
	if len(f.Rows) > MaxTransferRows {
		return fmt.Errorf("单次最多处理 %d 行，请分批处理", MaxTransferRows)
	}
	for i, row := range f.Rows {
		if len(row) != len(f.Columns) {
			return fmt.Errorf("数据第 %d 行字段数不一致", i+1)
		}
	}
	return nil
}

func ParseTableFile(format string, data []byte) (TableFile, error) {
	var f TableFile
	if len(data) > MaxTableFileBytes {
		return f, fmt.Errorf("文件超过 8 MiB，请分批导入")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return f, fmt.Errorf("请选择 UTF-8 文本文件")
	}
	switch format {
	case "csv":
		r := csv.NewReader(bytes.NewReader(data))
		header, err := r.Read()
		if err != nil {
			return f, fmt.Errorf("读取 CSV 表头失败: %w", err)
		}
		f.Columns = header
		if err := f.validate(); err != nil {
			return f, err
		}
		for {
			record, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return f, fmt.Errorf("CSV 格式错误: %w", err)
			}
			row := make([]*string, len(record))
			for i, value := range record {
				if value == `\N` {
					continue
				}
				if strings.HasPrefix(value, `\\`) {
					value = value[1:]
				}
				row[i] = &value
			}
			f.Rows = append(f.Rows, row)
			if len(f.Rows) > MaxTransferRows {
				break
			}
		}
	case "json":
		d := json.NewDecoder(bytes.NewReader(data))
		opener, err := d.Token()
		if err != nil || opener != json.Delim('[') {
			return f, fmt.Errorf("JSON 必须是对象数组")
		}
		for d.More() {
			item, err := d.Token()
			if err != nil || item != json.Delim('{') {
				return f, fmt.Errorf("第 %d 项需要 JSON 对象", len(f.Rows)+1)
			}
			values := map[string]*string{}
			for d.More() {
				token, err := d.Token()
				if err != nil {
					return f, err
				}
				name, ok := token.(string)
				if !ok {
					return f, fmt.Errorf("无效 JSON 字段名")
				}
				if _, exists := values[name]; exists {
					return f, fmt.Errorf("第 %d 项存在重复字段 %s", len(f.Rows)+1, name)
				}
				var raw json.RawMessage
				if err := d.Decode(&raw); err != nil {
					return f, err
				}
				if string(raw) == "null" {
					values[name] = nil
					continue
				}
				value := string(raw)
				if raw[0] == '"' {
					if err := json.Unmarshal(raw, &value); err != nil {
						return f, err
					}
				}
				values[name] = &value
			}
			if _, err := d.Token(); err != nil {
				return f, err
			}
			if len(f.Rows) == 0 {
				for name := range values {
					f.Columns = append(f.Columns, name)
				}
				sort.Strings(f.Columns)
				if err := f.validate(); err != nil {
					return f, err
				}
			}
			if len(values) != len(f.Columns) {
				return f, fmt.Errorf("第 %d 项字段不一致", len(f.Rows)+1)
			}
			row := make([]*string, len(f.Columns))
			for i, col := range f.Columns {
				val, exists := values[col]
				if !exists {
					return f, fmt.Errorf("第 %d 项缺少字段 %s", len(f.Rows)+1, col)
				}
				row[i] = val
			}
			f.Rows = append(f.Rows, row)
			if len(f.Rows) > MaxTransferRows {
				return f, fmt.Errorf("单次最多处理 %d 行，请分批导入", MaxTransferRows)
			}
		}
		if _, err := d.Token(); err != nil {
			return f, err
		}
		if _, err := d.Token(); err != io.EOF {
			return f, fmt.Errorf("数组后包含多余内容")
		}
	default:
		return f, fmt.Errorf("仅支持 CSV 和 JSON")
	}
	if len(f.Rows) == 0 {
		return f, fmt.Errorf("文件没有数据行")
	}
	return f, f.validate()
}

// EncodeTableExport 只生成保存对话框的文件内容，不执行任何语句。
func EncodeTableExport(format, payload string) ([]byte, error) {
	if len(payload) > MaxTableFileBytes*3 {
		return nil, fmt.Errorf("导出内容过大，请缩小范围")
	}
	if format == "sql" {
		var doc struct {
			Script string `json:"script"`
		}
		if err := json.Unmarshal([]byte(payload), &doc); err != nil {
			return nil, err
		}
		if len(doc.Script) > MaxTableFileBytes || strings.TrimSpace(doc.Script) == "" || strings.ContainsRune(doc.Script, 0) {
			return nil, fmt.Errorf("SQL 脚本为空、包含 NUL 或超过 8 MiB")
		}
		return []byte(doc.Script), nil
	}
	var table TableFile
	if err := json.Unmarshal([]byte(payload), &table); err != nil {
		return nil, err
	}
	return EncodeTableFile(format, table)
}

func EncodeTableFile(format string, f TableFile) ([]byte, error) {
	if err := f.validate(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	switch format {
	case "csv":
		out.WriteString("\ufeff")
		// 所有字段都加双引号，避免单列空串行被 CSV 读取器当成空行跳过。
		write := func(fields []string) {
			for i, field := range fields {
				if i > 0 {
					out.WriteByte(',')
				}
				out.WriteByte('"')
				out.WriteString(strings.ReplaceAll(field, `"`, `""`))
				out.WriteByte('"')
			}
			out.WriteString("\r\n")
		}
		write(f.Columns)
		for _, row := range f.Rows {
			fields := make([]string, len(row))
			for i, value := range row {
				if value == nil {
					fields[i] = `\N`
					continue
				}
				fields[i] = *value
				if strings.HasPrefix(*value, `\`) {
					fields[i] = `\` + *value
				}
			}
			write(fields)
		}
	case "json":
		out.WriteString("[\n")
		for i, row := range f.Rows {
			if i != 0 {
				out.WriteString(",\n")
			}
			values := make(map[string]*string, len(f.Columns))
			for j, name := range f.Columns {
				values[name] = row[j]
			}
			data, err := json.Marshal(values)
			if err != nil {
				return nil, err
			}
			out.Write(data)
			if out.Len() > MaxTableFileBytes {
				return nil, fmt.Errorf("导出超过 8 MiB，请缩小范围")
			}
		}
		out.WriteString("\n]\n")
	default:
		return nil, fmt.Errorf("仅支持 CSV 和 JSON")
	}
	if out.Len() > MaxTableFileBytes {
		return nil, fmt.Errorf("导出超过 8 MiB，请缩小范围")
	}
	return out.Bytes(), nil
}
