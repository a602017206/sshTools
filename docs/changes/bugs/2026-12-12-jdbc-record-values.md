# JDBC 空值和记录写入修复

## 背景

JDBC Agent 将数据库空值和空字符串都转换成空文本，导致查看、复制和按原行匹配时丢失差异。表数据页运行自定义 SQL 后，结果也可能沿用原表的写入目标。

## 范围

为行消息补充空值下标。Go 还原空值，前端按草稿键是否存在区分显式 NULL、空字符串和未编辑的字段。多行单元格使用展开编辑器以避免单行输入过滤换行符。保留 MySQL 兼容默认模式中反斜杠和引号的转义。仅允许可编辑表的自动浏览结果通过网格或表单写入。

## 修改文件

- `jdbc-agent/src/main/proto/jdbc_agent.proto`、`jdbc-agent/src/main/java/com/sshtools/jdbcagent/QueryServiceImpl.java`。
- `internal/service/jdbcproto/jdbc_agent.pb.go`、`internal/service/jdbc_gateway.go`、`internal/service/jdbc_gateway_test.go`、`internal/service/jdbc_profiles_integration_test.go`。
- `frontend/src/lib/databaseRecord.js`、`frontend/src/lib/tableQueryBuilder.js`、`frontend/src/lib/tableDataMutations.js`、`frontend/src/components/DatabaseTablePanel.svelte`、`DatabaseRecordForm.svelte`、`DatabaseCellEditor.svelte`、`frontend/test/jdbcProducts.test.js` 和前端构建产物。

## 验证

前端全量测试、Go 全量测试和静态检查、JDBC Agent 构建和测试通过。真实 DuckDB 与 SQLite 验证 `SELECT NULL, '', NULL`。模拟绑定浏览器回归中，跨行编辑、JSON 长整数、显式 NULL、筛选排序后的更新目标和自定义 SQL 只读均通过。

## 剩余风险

旧 Agent 不提供空值下标。未识别主键时仍按整行原值定位，完全重复的行可能同时命中。多行保存未提供事务回滚。特殊 SQL 模式和二进制字段需按数据库能力处理。
