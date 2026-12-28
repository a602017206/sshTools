# openGauss 条件加列语法提示

## 背景

在真实 openGauss Lite 6.0.0 中，ADD COLUMN IF NOT EXISTS 在 NOT EXISTS 处报语法错误。普通 ADD COLUMN 可以执行。

## 范围

仅当 openGauss 对该语句返回对应语法错误时追加建议。保留驱动错误及错误链，提醒先检查字段是否存在。不修改用户输入，不重放写入。

## 修改文件

`internal/service/jdbc_managed_gateway.go`、`internal/service/database_query_session_test.go`、`internal/service/live_databases_integration_test.go`。

## 验证

单元测试验证只执行一次，提示只针对 openGauss。实际实例验证提示、普通加列、查询、更新和回滚。金仓和 PostgreSQL 验证原始条件加列成功。

## 剩余风险

提示依赖服务端错误文本。其他版本和语言环境可能不同。
