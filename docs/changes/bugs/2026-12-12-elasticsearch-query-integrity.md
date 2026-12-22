# Elasticsearch 查询和文档编辑的精度与请求修复

## 背景

JavaScript 默认数字转换可能让长整型订单号在查询、编辑或提交时发生变化。无效查询、分页参数和无 ID 文档写入的请求处理也需要统一。

## 范围

- 使用 lossless-json 解析和序列化查询、Dev Tools 请求、文档与提案。普通安全整数仍可直接参与分页运算，长整数和高精度小数保留原始数值。Go 使用 json.Number 和 json.RawMessage。
- 校验 DSL 对象和分页范围，拒绝不完整响应。文档无 ID 时使用 POST，指定 ID 时使用 PUT。写入后清理旧命中结果。

## 修改文件

- `frontend/package.json`、`frontend/package-lock.json`、`frontend/src/lib/nativeDatabaseOperations.js`、`nativeCopilotApply.js`、`elasticsearchTemplates.js`、`frontend/src/components/workspaces/ElasticsearchWorkspace.svelte`、`frontend/test/elasticsearchTemplates.test.js`。
- `internal/service/native_elasticsearch_operations.go`、`native_elasticsearch_templates.go`、`native_elasticsearch_templates_test.go`。
- 重新生成 `frontend/build/assets/` 的入口和搜索工作区资源。详见[实现记录](../../development/2026-12-12-database-workspaces.md)。

## 验证

- 前端全量测试 376 项通过，覆盖数字 9007199254740993、1.234567890123456789、科学计数法及同值字符串，检查翻页、Dev Tools、文档回写与提案回填。
- 浏览器模拟查询响应，在命中列表打开文档并提交部分更新，核对编辑器与请求正文中的订单号保持 9007199254740993。
- `go test ./internal/service -v`、`go test ./...`、`go vet ./...`、前端生产构建与 Wails macOS arm64 编译通过。

## 剩余风险

未连接真实 Elasticsearch。客户端无法恢复上游已舍入的数字，实际存储精度仍受索引映射约束。
