# ES Dev Tools 多请求编辑与执行

## 背景

原面板分别填写方法、路径和请求体，批量执行需要逐条加入队列。排查索引和查询时需要在同一份文本中保留多条请求，直接选择执行范围并对照响应。

## 范围

- Elasticsearch 与 OpenSearch 共用多请求编辑器，支持行号、请求头与 JSON 高亮、方法和路径补全、查询参数、DSL 与索引字段建议。
- 可格式化选区或全文，按选区、全部、光标所在请求或请求头左侧按钮执行。选区不完整时提示并阻止发送。
- 逐条展示结果、耗时和失败原因，保留停止后续、请求队列、历史回填和写入确认。宽屏并排显示，窄屏上下排列。
- 继续使用现有 Wails 绑定及 Go 服务，未扩大可执行方法和路径范围。

## 修改文件

- `frontend/src/components/workspaces/ElasticsearchWorkspace.svelte` 和 `ElasticsearchRequestEditor.svelte`。
- `frontend/src/lib/elasticsearchConsole.js`、`frontend/test/elasticsearchConsole.test.js` 和 `frontend/build/assets/` 中重新生成的生产资源。
- 设计见 `docs/designs/2026-12-23-es-request-editor.md`，使用及复测说明见 `docs/development/2026-12-23-es-request-editor.md`。

## 验证

- 前端 `node --test test/*.test.js` 共 456 项通过，包含 8 项新测试。服务层 `go test ./internal/service -v`、全量 `go test ./...` 和 `git diff --check` 通过。
- 本地 Chrome 配合模拟 Wails 绑定验证自动补全、Tab 接受、选区格式化和执行、当前请求、行首按钮、取消写入、失败分条显示、停止、队列、历史、助手隔离和切换标签。另检查 490 像素宽深色窗口及 OpenSearch 的基本执行。
- Wails 本地构建 macOS arm64 版本 `v0.0.28-local.20261223.1504`，签名验证、ZIP 解压比对、DMG 完整性和两份 SHA-256 校验通过。未创建或推送 Git 标签。

## 剩余风险

- 浏览器使用模拟 ES 与 OpenSearch 响应，未连接实际集群。自动补全依赖可见索引与读取映射的权限。
- 每批最多 30 条，请求体使用标准 JSON。执行前的本地校验失败会阻止整批发送，服务端单条失败后仍继续，已执行的写入不会自动回滚。安装包使用本地临时签名，未经 Apple 公证。
