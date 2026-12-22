# JDBC 表字段范围及大对象结果修复

## 背景

JDBC 的 getColumns 按模式匹配，表名中的下划线或百分号可能使另一个表的字段出现在设计和导入映射中。直接对字节数组或大对象句柄调用 toString 也可能把 Java 对象标识写入导出结果。

## 范围

按请求的表名和指定 Schema 再次筛选元数据。将 JDBC 字节数组及 BLOB 转换为带 0x 前缀的十六进制文本，CLOB 按文本读取。保留独立 NULL 标记。

## 修改文件

- `jdbc-agent/src/main/java/com/sshtools/jdbcagent/MetadataServiceImpl.java`
- `jdbc-agent/src/main/java/com/sshtools/jdbcagent/QueryServiceImpl.java`
- `jdbc-agent/src/test/java/com/sshtools/jdbcagent/MetadataServiceImplTest.java`

## 验证

`./scripts/test-jdbc-agent.sh` 通过。H2 测试创建 USER_NAMES 和 USERXNAMES，确认按下划线名称取列不会混入另一对象，并验证字节数组、BLOB 和中文 CLOB。新 Agent 通过 SQLite、DuckDB 集成测试。

## 剩余风险

名称比对沿用驱动兼容的忽略大小写规则。仅大小写不同的引用标识符和驱动私有大对象实现需要进一步验证。十六进制会放大结果体积，超大对象仍受进程内存和传输上限约束。
