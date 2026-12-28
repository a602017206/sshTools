# Redis 键树、类型筛选与 JSON 编辑

## 背景

单前缀浏览不方便同时对照多个业务目录。遇到复杂 JSON 时，用户需要手动在长文本中定位字段，误改数字或标点的风险较高。

## 范围

- Redis 默认打开键树，支持多目录同时展开、切换列表和五种分隔符。键名搜索和类型筛选可以叠加，并显示当前加载范围内的数量。
- 普通 String 中的 JSON 和原生 RedisJSON 可使用树或原文查看。支持搜索定位、修改字段名和值类型、新增子项、删除节点、撤销草稿。保存后保留原来的 Redis 类型，未改动 TTL 时保留过期时间。切换键或逻辑库前提醒未保存的修改。
- Redis 工作区按需加载，保留已有 MATCH、分页、批量操作、实例概览和 CLI。

## 修改文件

- 服务层涉及 `internal/service/native_database.go`、`native_redis.go`、`native_redis_operations.go` 与 `native_redis_test.go`。绑定更新 `frontend/wailsjs/go/models.ts`。
- 面板涉及 `frontend/src/components/NativeDatabasePanel.svelte`、`RedisKeyEditor.svelte` 及 `workspaces/` 下的 `RedisWorkspace.svelte`、`RedisKeyBrowser.svelte`、`RedisJsonEditor.svelte`。
- 逻辑涉及 `frontend/src/lib/redisBrowser.js`、`redisJsonTree.js` 和 `nativeDatabaseOperations.js`。增加 `frontend/test/redisTrees.test.js`，同步 `frontend/build/assets/` 生产资源。
- 设计和实现记录分别见 `docs/designs/2026-12-23-redis-key-json-tree.md` 与 `docs/development/2026-12-23-redis-key-json-tree.md`。

## 验证

- `go test ./internal/service -v`、`go test ./...`、`git diff --check` 通过。前端 `node --test test/*.test.js` 共 432 项通过。
- 独立 Redis 8.12.2 加载 RedisJSON，验证七类键、两种 JSON 写入、19 位整数、毫秒级到期时间保持、过期后拒绝重建及大值截断。已关闭临时实例。
- Chrome 通过模拟绑定从原生数据库面板验证明暗主题、分页和组合筛选、节点查找与前后跳转、节点增删改、无效输入、草稿确认、保存参数及截断只读。
- 本地构建 `v0.0.28-local.20261223.1040`，macOS arm64 临时签名验证、ZIP 解压比对、DMG 和 SHA-256 校验通过。未创建或推送标签。

## 剩余风险

- 类型与数量仅反映已加载的键，变化中的数据需重新扫描。TYPE 权限不足时显示未知。原生 JSON 需要相应的 RedisJSON 命令权限。有过期时间的 String 保持 TTL 需支持 KEEPTTL。
- JSON 完整编辑预览最多 256 KiB。超出树的节点数或深度限制时回退原文，截断预览禁止保存。保存写回整个值，不能自动合并其他客户端的并发修改。
- 浏览器交互与真实 Redis 服务分开验证，未连接业务数据库。安装包供本机使用，未做 Apple 公证。
