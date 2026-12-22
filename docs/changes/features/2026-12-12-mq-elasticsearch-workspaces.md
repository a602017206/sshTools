# 三种消息队列调试与 Elasticsearch 工作区

## 背景

旧版消息页只展示 Topic、队列和分区信息，无法模拟收发。搜索工作区缺少模板管理，固定分栏也挤占了查询和结果空间。目标是让用户在当前连接中完成一次消息验证或一次模板变更，并明确操作会不会写入集群。

## 范围

- Kafka、RabbitMQ、RocketMQ 共用调试界面，默认在会话内模拟发送与消费。切换真实集群后支持单条发送、限量读取、结果过滤和消息详情。发送前确认连接和目标，RabbitMQ 取样前额外确认重新入队。
- Elasticsearch 增加索引模板、组件模板和旧版模板的搜索、查看、复制、新建、编辑及保存。组合索引模板可以向集群提交模拟请求。保存前确认目标，检查远端变动并保护未保存草稿。
- Discover 提供时间筛选、分页、文档详情和原始响应。索引页可检索映射字段。Dev Tools 提供预设请求、历史回填和执行快捷键。
- 消息及搜索页按需加载，统一工具栏、可调宽度的资源列表、代码编辑器、空状态和明暗主题。窄窗口改用下拉选择。通用资源页增加按名称筛选，关系表和 Redis 调整布局与主题色。

## 修改文件

- 消息服务涉及 `internal/service/native_messages.go`、`native_kafka.go`、`native_rabbitmq.go`、`native_rocketmq.go`、`native_messages_test.go`，依赖记录在 `go.mod` 和 `go.sum`。
- 搜索服务涉及 `internal/service/native_elasticsearch_operations.go`、`native_elasticsearch_templates.go` 和 `native_elasticsearch_templates_test.go`。
- 入口和表格涉及 `frontend/src/components/NativeDatabasePanel.svelte`、`DatabaseTablePanel.svelte`、`RedisKeyEditor.svelte`。该目录的 `workspaces/` 下修改或新增 `KafkaWorkspace.svelte`、`ElasticsearchWorkspace.svelte`、`ElasticsearchTemplates.svelte`、`GenericNativeWorkspace.svelte`、`RedisWorkspace.svelte`、`ResourceBrowser.svelte`、`JsonEditor.svelte`、`workspace.css`。
- 前端逻辑涉及 `frontend/src/lib/nativeDatabaseWorkspace.js`、`nativeDatabaseOperations.js`、`messageDebug.js`、`elasticsearchTemplates.js`。测试涉及 `frontend/test/messageDebug.test.js`、`elasticsearchTemplates.test.js`。
- 前端依赖为 `frontend/package.json` 和 `frontend/package-lock.json`。重新生成 `frontend/build/assets/` 中的入口、共享模块、编辑器及按需加载的工作区资源。
- [设计记录](../../designs/2026-12-12-database-workspaces.md)和[开发与操作说明](../../development/2026-12-12-database-workspaces.md)。

## 验证

- `go test ./internal/service -v`、`go test ./...`、`go vet ./...` 通过。Kafka 使用 kfake 走完整收发协议，Elasticsearch 通过 httptest 核对请求与响应。RabbitMQ 和 RocketMQ 用测试替身验证批次重新入队与位点处理。
- 在 `frontend/` 运行 `node --test test/*.test.js src/lib/*.test.js`，376 项全部通过。临时浏览器测试使用模拟绑定验证三种队列的本地收发、真实模式确认与取消、模板分类切换、模拟、草稿保护、复制和保存，检查明暗主题及 470 像素窗口。
- `npm run build` 完成 Vite 生产构建和 JDBC Agent 暂存。以已有绑定和前端资源执行 `wails build -s -skipbindings -m -nosyncgomod -nopackage -o AHaSSHTools-DBCheck`，通过 macOS arm64 编译。未签名分发。

## 剩余风险

- 未接入业务集群。连接沿用原有认证配置，真实收发还受 ACL、Broker 路由和队列策略影响。RabbitMQ 取样可能触发重投或改变顺序。RocketMQ 目标由可写队列路由提供。
- 模板 API 的可用性取决于集群版本与授权。更新前的远端比对和写入分为两次请求，仍存在并发修改窗口。模板定义或响应超过 4 MiB 时会停止操作。
- 本次覆盖桌面工作区，未变更 Flutter 客户端，也未覆盖完整 Kibana 产品功能。
