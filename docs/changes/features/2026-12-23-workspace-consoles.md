# 搜索、消息、容器、隧道与缓存的工作区增强

## 背景

希望在各工作区直接完成连续调试，保留每条操作的反馈，并让提示匹配正在使用的服务。此前 CLI 只有单次执行结果，原生数据源的助手提示也共用缓存示例。

## 范围

- Elasticsearch 和 OpenSearch 的 Dev Tools 增加索引路径建议、用途提示、请求队列、逐条结果、复制和回填。
- Kafka 新增分区同步状态、按位点继续拉取、会话批次回看和只读 JSON 树。
- Docker 新增日志级别、区分大小写、匹配上下文、暂停及恢复显示。
- SSH 隧道新增监听冲突提示、常见错误诊断、重试可见异常、报告复制和状态记录搜索。
- Redis CLI 增加命令和已加载键名补全、语法高亮、中文用法、历史、选区和当前行执行、按行批量执行和独立结果。后端保留引号内空格和空参数，转换嵌套响应。
- 应用内原生数据源助手按当前数据源选择提示，移除通用工具说明中的缓存示例。

## 修改文件

- 前端组件位于 `frontend/src/components/`，包含 `DockerContainerDetail.svelte`、`TunnelWorkspace.svelte` 及 `workspaces/` 下的 `ElasticsearchWorkspace.svelte`、`KafkaWorkspace.svelte`、`RedisWorkspace.svelte`、`RedisConsole.svelte`、`OperationResults.svelte`。
- 前端逻辑位于 `frontend/src/lib/` 下的 `operationSeries.js`、`redisConsole.js`、`messageDebug.js`、`dockerLogs.js`、`tunnelRules.js`，另更新 `frontend/test/workspaceConsoles.test.js` 与 `frontend/build/assets/`。
- 后端位于 `internal/service/` 下的 `native_redis_operations.go`、`native_redis_cli_test.go` 和 `copilot/` 下的 `service.go`、`tools.go`、`workspace_prompt_test.go`。
- 设计与实现说明分别见 `docs/designs/2026-12-23-workspace-consoles.md` 和 `docs/development/2026-12-23-workspace-consoles.md`。

## 验证

- 服务测试 `go test ./internal/service -v`、全量 `go test ./...`、前端 `node --test test/*.test.js` 的 448 项测试以及 `git diff --check` 通过。
- 浏览器经临时管道调用 Go 会话与独立 Redis 8.12.2，验证补全、提示、历史、空值、嵌套映射、批量错误、只读拦截、选区执行、当前行、切库保护和停止后续命令。另用模拟绑定验证 ES、Kafka、容器和隧道的主要流程及窄屏深色显示。
- macOS arm64 本地包 `v0.0.28-local.20261223.1151` 通过临时签名验证、ZIP 解压比对、DMG 完整性校验和两份 SHA-256 校验。未创建或推送标签。

## 剩余风险

- 未接入业务集群、实际容器或隧道。AI 提示按生成的上下文做单元验证，未调用外部模型。应用外聊天客户端的后续推荐不受此项目控制。
- 命令提示为本地词表，扩展模块和服务端版本可能影响可用命令。批量执行不保证事务性。日志级别和端口冲突为本地判断，仍需结合服务状态确认。安装包仅做本地临时签名，未做 Apple 公证。
