# Redis Stream 消息与消费管理

## 背景

键树可识别 Stream，原详情区缺少消息浏览、结构化查看和消费管理。需要能直接查阅消息并处理积压，同时避免普通查看影响业务消费进度。

## 范围

- 支持创建 Stream、自动或手动指定新增消息 ID、多字段追加、单条删除、正反序分页及按 ID、字段名或值跨页搜索。
- 消息详情支持切换字段、只读 JSON 树、查找和复制，保留字段顺序、同名字段与大整数原文。
- 消费组支持新建、调整投递位置与删除。消费者支持查看空闲时长、创建和删除。待确认消息可按消费组、消费者分页查看、确认或设置最短空闲时间后转交。
- 删除有待确认消息的消费者时拒绝执行。确认和转交前校验当前归属。删除正文、删除组、确认消息均单独提示影响范围。

## 修改文件

- 后端涉及 `internal/service/native_redis.go`、`native_redis_operations.go`、`native_redis_stream.go`、`native_redis_stream_change.go`、`native_redis_test.go` 和 `native_redis_stream_test.go`。
- 前端涉及 `frontend/src/components/workspaces/` 下的 `RedisWorkspace.svelte`、`RedisStream.svelte`、`RedisStreamDialog.svelte`、`RedisJsonEditor.svelte`，以及 `frontend/src/lib/redisStream.js`、`frontend/test/redisStream.test.js` 和 `frontend/build/assets/` 下的生产资源。
- 设计记录见 `docs/designs/2026-12-23-redis-stream.md`，实现与复测见 `docs/development/2026-12-23-redis-stream.md`。

## 验证

- `go test ./internal/service -v`、`go test ./...`、`git diff --check` 和前端 440 项测试通过。
- 独立 Redis 8.12.2 上通过 812 条消息的分页与消费管理测试。浏览器通过临时测试管道连接 Go 会话和真实 Redis，完成新建键、正反序翻页、搜索、JSON 树、多字段追加和删除、组和消费者管理、待确认筛选、翻页、转交与确认。另复测四种集合、String 和 RedisJSON。未连接业务数据库。
- 本地构建 macOS arm64 版本 `v0.0.28-local.20261223.1130`，签名验证、ZIP 解压比对、DMG 校验和两份 SHA-256 校验均通过。未创建或推送 Git 标签。

## 剩余风险

- 搜索稀疏匹配可能遍历整个流。停止查找后不再请求下一批，已发出的请求可能仍在执行。大消息详情有预览上限，单字段最大 256 KiB，整条最多 2 MiB 或 1000 个字段。
- 追加依赖 XADD NOMKSTREAM，创建消费者依赖 XGROUP CREATECONSUMER。删除消费者、确认和转交需要 EVAL 及对应 Stream 命令权限。只在 Redis 8.12.2 上做了实际联调。浏览器用管道代替桌面绑定，未在正式业务环境测试。安装包为本地临时签名，未经 Apple 公证。
