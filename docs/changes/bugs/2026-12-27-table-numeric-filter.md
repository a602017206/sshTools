# 修复整数列包含筛选报错和错误分类

## 背景

在 PostgreSQL 和金仓表格中添加筛选条件，默认选择整数主键和“包含”。输入 12 后报 `operator does not exist: integer ~~ unknown`，界面误报连接失败。相同操作在本次 openGauss 实例上可以正常执行。

## 范围

对 PostgreSQL 和金仓方言下的包含、不包含条件，生成 `CAST(字段 AS TEXT)` 后再做模式匹配。等值比较、大小比较、空值判断和排序继续按原类型处理。手写 SQL 原样执行，服务端返回的操作符不匹配错误归为 `QUERY_FAILED`。

## 修改文件

- `frontend/src/lib/tableQueryBuilder.js`、`frontend/test/tableQueryBuilder.test.js`
- `internal/service/jdbc_errors.go`、`internal/service/jdbc_errors_test.go`
- `scripts/desktop-db/scenarios.js`

## 验证

前端生成 SQL 单测和 `TestJDBCOperatorMismatchIsQueryError` 通过。三种关系库各 33 行测试数据，整数列包含 12 时只返回主键 12，不包含 2 时返回 20 条并逐行核对。另在 PostgreSQL 和金仓手写不兼容的 LIKE，确认保留查询错误且下一条可以执行。

## 剩余风险

包含匹配按数据库文本表示进行。大表带前导通配符的模糊匹配可能需要全表扫描。其他方言和本地化错误文案未逐项测试。
