# Redis 集合分页、搜索和单项编辑

## 背景

Hash、List、Set 和 ZSet 原来只能看到有限的预览项，大集合无法从界面编辑。整键重建不适合分页后只调整一项，成员中的 JSON 也缺少结构化编辑入口。

## 范围

- 四种集合均可跨页搜索、切换每页条数、前后翻页、停止长搜索、单项新增修改及确认删除。Hash 支持字段改名，List 支持头尾新增和上下移动，ZSet 支持编辑分数。
- 点击 JSON 值或编辑按钮进入树形编辑器，可在原文和树之间切换。普通文本保持原文编辑。写入只提交当前项，键级 TTL 单独设置。
- 新增过时数据及重名检查。只剩最后一项时提示删除会同时移除键。非 UTF-8 或超出预览限制的记录禁止写回。

## 修改文件

- 服务层为 `internal/service/native_redis.go`、`native_redis_operations.go`、`native_redis_collection.go`、`native_redis_item.go`，测试为 `native_redis_test.go` 和 `native_redis_collection_test.go`。
- 前端为 `frontend/src/components/RedisKeyEditor.svelte` 以及 `workspaces/` 下的 `RedisWorkspace.svelte`、`RedisCollection.svelte` 和 `RedisJsonEditor.svelte`，分页与提交逻辑为 `frontend/src/lib/redisCollection.js`，测试为 `frontend/test/redisCollection.test.js`。同步 `frontend/build/assets/` 的生产资源。
- 设计记录为 `docs/designs/2026-12-23-redis-collections.md`，实现记录为 `docs/development/2026-12-23-redis-collections.md`。

## 验证

- `go test ./internal/service -v`、`go test ./...`、`git diff --check` 通过，前端 436 项测试通过。
- 使用临时 Redis 8.12.2 实例验证四种集合各 1157 项的分页和搜索，检查单项操作、过期时间及冲突拒绝。已关闭测试实例。
- 通过模拟绑定完成 Chrome 表格与弹窗交互验证，复测原有 String 和 RedisJSON 编辑。
- 本地 macOS arm64 版本 `v0.0.28-local.20261223.1104` 构建通过。临时签名、ZIP 解压比对、DMG 验证及两份 SHA-256 校验均通过。未创建或推送标签。

## 剩余风险

- 搜索稀疏匹配时可能遍历整个集合。停止操作阻止后续请求，已发送的批次仍会完成。动态变化的集合没有跨页快照，成员持续变化时需刷新。
- 单项写入要求 Redis 账号具有 WATCH、MULTI、EXEC 和相关读写命令权限。保留的是键级过期时间，未处理 Hash 单字段的独立过期策略。超过 256 KiB 的字段名或值仅供预览。
- 浏览器和真实 Redis 分开验证，未连接用户业务实例。安装包仅做本地临时签名，未经 Apple 公证。
