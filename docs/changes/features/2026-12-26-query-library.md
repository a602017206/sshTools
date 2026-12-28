# SQL 查询库与兼容数据库

## 背景

在不同查询页反复查找诊断语句会打断操作，部分兼容数据库缺少独立的产品入口和选库逻辑。

## 范围

两个 SQL 编辑器增加查询库和分结果耗时。接入 Percona Server、TimescaleDB、Greenplum 的选库、驱动、元数据和方言。将 MySQL 的独立选库会话扩展到 MariaDB、TiDB 和 OceanBase 的 MySQL 模式。

## 修改文件

- `frontend/src/components/DatabaseTablePanel.svelte`、`SqlLibrary.svelte`、`TerminalPanel.svelte`，以及 `frontend/src/lib/jdbcProducts.js` 和 `sqlLibrary.js`。
- `internal/config/database.go`，`internal/service/` 下的 `database_service.go`、`jdbc_managed_gateway.go`、`sql_script.go`、`table_transfer.go`、`database_query_session_test.go`。
- `frontend/test/` 下的 `jdbcProducts.test.js`、`sqlLibrary.test.js`、`operationsDesk.test.js` 和 `frontend/build/assets/` 的生产资源。

参见[工作台设计](../../designs/2026-12-26-operations-workbench.md)和[实现与验证记录](../../development/2026-12-26-operations-workbench.md)。

## 验证

回归所选数据库、模式切换和驱动映射。通过生产资源验证 MySQL 变量和递归 CTE 按顺序传给同一会话，跨库与表格编辑器各自隔离，切库失败时阻止执行。收藏在新页打开后不会自动执行。

## 剩余风险

收藏为本地明文。未连接真实数据库，扩展视图和监控语句依赖服务版本及权限。Greenplum 暂不支持表格直接编辑与导入。
