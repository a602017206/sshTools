# ES 和 Redis 监控看板

## 背景

原有 ES 集群快照以节点表、分片表为主，Redis 概览局限在键详情右侧。两个页面都缺少连续采样和从异常指标到具体资源的快捷操作。此次采用与 Kafka 相同的状态栏、指标、资源图和可筛选表格。

## 范围

- ES 支持节点的 JVM、CPU、系统内存、可用磁盘和角色视图，活跃分片占比、分片查询和写入速率、节点峰值趋势。点击节点和未分配指标定位分片，保留已有的分配诊断与索引跳转。
- Redis 的实例概览使用整个工作区。展示内存限额、连接和阻塞、操作速率、命中、淘汰、流量、复制与持久化。逻辑库支持排序、搜索、过期筛选和跳转。集群模式附加槽位和节点信息。
- 支持手动和 5、15、30、60 秒刷新，按可见性暂停，保留最近 40 个样本。权限不全和失败时提示影响范围。保留原有工作区默认入口与草稿保护。
- 原 KafkaGlyph 提取为共享 MonitorGlyph，公共样式提取为 monitor.css，Kafka 的消息和编辑样式单独保留。

## 修改文件

- `internal/service/native_elasticsearch.go`、`internal/service/native_redis_monitor.go`、`internal/service/native_instance_monitor_test.go`
- `frontend/src/lib/instanceMonitor.js`、`frontend/test/instanceMonitor.test.js`
- `frontend/src/components/workspaces/` 下的 `ElasticsearchWorkspace.svelte`、`ElasticsearchMonitor.svelte`、`RedisWorkspace.svelte`、`RedisOverview.svelte`、`MonitorFrame.svelte`、`MonitorChart.svelte`、`MonitorGlyph.svelte`、`monitor.css`
- 同目录的 `KafkaWorkspace.svelte`、`KafkaOverview.svelte`、`KafkaMonitor.svelte` 和 `kafka.css`
- [设计](../../designs/2026-12-28-es-redis-monitor.md)、[开发说明](../../development/2026-12-28-es-redis-monitor.md)、[回归记录](../process/2026-12-28-es-redis-monitor.md)

## 验证

`go test -count=1 ./internal/service -v`、`go test -count=1 ./...`、`go vet -tags=integration ./...`、`go test -race -count=1 -run 'RedisMonitor|ElasticsearchMonitor' ./internal/service` 均通过。前端 `npm test` 通过 510 项，`npm run test:e2e` 通过 14 项，包括 Kafka 共享样式回归。另检查了浅色、深色与窄窗口布局。

## 剩余风险

ES 查询和写入速度基于分片操作计数，与应用请求数可能不同。Redis 集群模式的资源与业务指标仅代表当前连接节点。超大集群的响应体大小和授权策略可能使部分明细不可用。
