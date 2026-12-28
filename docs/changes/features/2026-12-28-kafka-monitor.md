# Kafka 集群监控与工作区优化

## 背景

Kafka 工作区打开后首先展示模拟消息操作，无法判断集群状态、定位副本异常或查看消费滞后。值班人员需要在同一连接中从集群概况切换到具体消息。

## 范围

- 工作区增加集群监控、消费组、Topic 详情、消费消息和发送消息五个入口，适配明暗主题和窄窗口。
- 展示集群 ID、Controller、Broker 的 Leader 和副本分布、分区健康、业务 Topic、位点增速。支持节点筛选、异常筛选、搜索、排序、分页、分区跳转、手动刷新和按需轮询。
- 消费组按选中项读取协调节点、成员数量、分配策略、客户端、提交位点、末尾位点与积压。未知位点不计入总数。定位按钮可填入真实分区与位点，仍需手动拉取。
- 消费页补充分区快照和消息 Key，发送区分模拟与真实发送，沿用现有真实发送确认和分区草稿机制。

## 修改文件

- `go.mod`、`internal/service/native_kafka_monitor.go`、`internal/service/native_kafka_monitor_test.go`
- `frontend/src/components/workspaces/` 下的 `KafkaWorkspace.svelte`、`KafkaMonitor.svelte`、`KafkaOverview.svelte`、`KafkaGroups.svelte`、`KafkaGlyph.svelte`、`kafka.css`
- `frontend/src/lib/kafkaMonitor.js`、`frontend/src/lib/nativeDatabaseWorkspace.js`、`frontend/test/kafkaMonitor.test.js`
- [设计记录](../../designs/2026-12-28-kafka-monitor.md)、[实现与复现](../../development/2026-12-28-kafka-monitor.md)、[桌面验证记录](../process/2026-12-28-kafka-monitor.md)

## 验证

- `go test -count=1 ./internal/service -v`、`go test -count=1 ./...`、`go vet -tags=integration ./...`、`go test -race -count=1 -run Kafka ./internal/service` 通过。覆盖三节点协议、已提交与未提交分区、空组名和大位点。
- 前端 `npm test` 通过 506 项，`npm run test:e2e` 通过 12 个场景。浏览器覆盖采集失败、权限不全、分区跳转、消费组按需查询、超大位点和模拟收发。原生桌面场景采用本机三节点 Kafka 3.9.1。
- `git diff --check` 通过。

## 剩余风险

可见资源受账号授权和服务版本限制。位点变化可能包含事务及压缩产生的空洞。监控只统计可见的业务 Topic，历史在当前连接内保留，未覆盖 JMX 主机指标。超过一万个分区时跳过自动起止位点采集。
