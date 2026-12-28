# 修复跨库元数据和相邻模式混入

## 背景

三个真实关系库均复现跨库时主连接返回错误的模式及同名表字段。模式名中的下划线还会被 JDBC 当成通配符。

## 范围

复用目标库短连接读取表、模式、列和例程，结束后释放连接。代理按返回的真实模式名核对表、视图和例程。没有指定模式时保留原有行为。

## 修改文件

- `internal/service/jdbc_managed_gateway.go`、`internal/service/database_query_session_test.go`
- `jdbc-agent/src/main/java/com/sshtools/jdbcagent/MetadataServiceImpl.java`
- `jdbc-agent/src/test/java/com/sshtools/jdbcagent/MetadataServiceImplTest.java`
- `internal/service/live_databases_integration_test.go`

## 验证

修复前 H2 列表包含相邻模式的表，三个真实服务端都返回了主库同名表字段。修复后 H2、PostgreSQL、金仓 PG 兼容模式及 openGauss Lite 的相关用例通过。PostgreSQL 还验证了跨库函数读取。

## 剩余风险

跨库读取会临时增加一次建连开销，目标库必须允许当前用户连接。其他厂商驱动的 Schema 返回行为尚未逐个实测。
