package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"AHaSSHTools/internal/service"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// SelectTableImportFile 只读取本机对话框选中的文件。
func (a *App) SelectTableImportFile() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择数据文件", Filters: []runtime.FileFilter{{DisplayName: "CSV / JSON", Pattern: "*.csv;*.json"}}})
	if err != nil || path == "" {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, service.MaxTableFileBytes+1))
	if err != nil {
		return "", err
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	table, err := service.ParseTableFile(format, data)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(map[string]any{"name": filepath.Base(path), "columns": table.Columns, "rows": table.Rows})
	return string(encoded), err
}

func (a *App) SaveTableExport(format, name, payload string) (string, error) {
	data, err := service.EncodeTableExport(format, payload)
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "导出数据", DefaultFilename: filepath.Base(name) + "." + format,
		Filters: []runtime.FileFilter{{DisplayName: strings.ToUpper(format), Pattern: "*." + format}},
	})
	if err != nil || path == "" {
		return "", err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".export-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	closeErr := temp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) ApplyTableRows(sessionID, payload string) (int, error) {
	if a.jdbcGateway == nil {
		return 0, fmt.Errorf("JDBC 服务尚未启动")
	}
	return a.jdbcGateway.ApplyTableRows(sessionID, payload)
}
