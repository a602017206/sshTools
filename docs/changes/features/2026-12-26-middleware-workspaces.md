# 缓存、搜索与消息工作区

## 背景

不同协议的资源和管理接口存在差异，用户需要按产品查看缓存、搜索集群和队列的运行状态。

## 范围

接入 KeyDB、Valkey 与 OpenSearch。Memcached 支持按键查询、新增、CAS 更新、删除和统计。Elasticsearch 与 OpenSearch 增加索引别名和线程池。RabbitMQ 增加当前虚拟主机的队列快照、积压筛选及详情跳转。

## 修改文件

- `app.go` 和 `internal/service/` 下的 `native_database.go`、`native_elasticsearch.go`、`native_elasticsearch_operations.go`、`native_memcached.go`、`native_memcached_keys.go`、`native_rabbitmq.go`、`native_workbench_test.go`、`copilot/service.go`、`copilot/tools.go`。
- `frontend/src/components/` 下的 `AddAssetDialog.svelte`、`NativeDatabasePanel.svelte`、`icons/DatabaseTypeIcon.svelte`、`workspaces/MemcachedWorkspace.svelte`、`workspaces/ElasticsearchWorkspace.svelte`、`workspaces/KafkaWorkspace.svelte` 和 `workspaces/ServiceMetrics.svelte`。
- `frontend/src/lib/` 下的 `assetDomain.js`、`databaseTypeCatalog.js`、`databaseTypeIcon.js`、`nativeDatabaseTypes.js`、`nativeDatabaseWorkspace.js`、`copilotContext.js`、`memcached.js` 和 `serviceMetrics.js`。
- `frontend/test/` 下的 `databaseTypeIcon.test.js`、`nativeDatabaseTypes.test.js`、`operationsDesk.test.js` 和 `frontend/build/assets/` 的生产资源。

参见[工作台设计](../../designs/2026-12-26-operations-workbench.md)和[实现与验证记录](../../development/2026-12-26-operations-workbench.md)。

## 验证

在回环 TCP 和 HTTP 测试中验证缓存文本、多行、未命中、二进制、版本冲突，搜索请求和 RabbitMQ 只读队列快照。模拟页面验证缓存修改与换键保护、KeyDB 和 Valkey 扫描、别名与线程池切换、队列翻页及筛选。

## 剩余风险

Memcached 仅支持无认证文本协议，单值限制 1 MiB。保存会重新设置 TTL，删除按键名执行。RabbitMQ 需要管理接口，OpenSearch 需可用的 REST 权限和受信任的 HTTPS 证书。尚未跨真实集群版本联调。
