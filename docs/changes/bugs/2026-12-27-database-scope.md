# 修复库节点查询和表格操作使用原库的问题

## 背景

在 PostgreSQL 的第二个库上右键新建查询，标题显示目标库，`current_database()` 却返回原库。打开目标表时同样读到了原库。如果两边表名相同，编辑操作有改错数据的风险。

## 范围

PostgreSQL、金仓和 openGauss 库节点的查询和 SQL 文件使用目标库独立连接。只选择库时保留服务器搜索路径，指定模式时同时核对实际库和模式。目标不符立即停止。对象栏默认显示 public，跨库的表格浏览、保存、删除、批量更新与对象菜单操作使用临时连接并在结束时释放，独立于编辑器事务。批量更新按实际影响行数提示。

## 修改文件

- `internal/config/database.go`
- `internal/service/{database_service,jdbc_gateway,jdbc_managed_gateway,sql_file,database_query_session_test}.go`
- `frontend/src/components/{DatabaseTablePanel,SelectedDatabaseObjects}.svelte`
- `frontend/src/lib/{jdbcProducts,databaseObjectSession}.js`
- `frontend/test/{jdbcProducts,databaseObjectSession}.test.js`
- `scripts/desktop-db/scenarios.js`

## 验证

`TestDatabaseNodeQueryScope` 验证目标错误时拒绝执行，以及库节点执行文件后关闭临时会话。前端单测检查会话隔离和释放。三种真实关系库在两个库中建立同名表，界面查询、修改、刷新、删除后再次查询，目标表为空且原库保留原记录。另在 PostgreSQL 和金仓验证复制表及删除副本。

## 剩余风险

跨库操作会增加短连接。表设计和数据传输仍要求直连目标库。public 不可见时需显式选择有权限的模式。共用逻辑的 TimescaleDB、Greenplum 未实测。
