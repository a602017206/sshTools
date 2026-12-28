# 修复 MySQL 编辑器已选库却提示未选择数据库

## 背景

查询页展示所选库名，但执行 SQL 沿用了可能没有默认库的主连接。变量赋值可以成功，随后 `SELECT ... INTO @变量 FROM 表名` 因未选择数据库失败，且原错误被归类为连接失败。

## 范围

新建查询和表格 SQL 编辑器为选中库的 MySQL 标签页各自建立会话。首次执行时切库并校验，后续复用会话。切库失败阻止执行，重连后中断原批次。保留其他产品已有的 Schema 处理及未选库时的服务器级查询入口。

## 修改文件

- `frontend/src/lib/jdbcProducts.js`、`frontend/src/components/DatabaseTablePanel.svelte`、`frontend/build/assets/index.js` 更新编辑器会话选择和生产资源。
- `internal/config/database.go`、`internal/service/database_service.go`、`internal/service/jdbc_gateway.go`、`internal/service/jdbc_managed_gateway.go`、`internal/service/jdbc_errors.go` 处理选库、校验、重连和报错。
- `internal/service/database_query_session_test.go` 和 `frontend/test/jdbcProducts.test.js` 增加回归测试。
- 设计与实现见 `docs/designs/2026-12-24-mysql-query-database.md` 和 `docs/development/2026-12-24-mysql-query-database.md`。

## 验证

- 修复前新增的三项 MySQL 后端测试均因不支持独立查询会话失败。修复后 `go test -v ./internal/service` 和 `go test ./...` 通过。
- 前端 `node --test test/*.test.js` 共 479 项通过。Chrome 加载生产资源，以模拟 Wails 接口检查批量、选区、当前语句、递归 CTE 传递、跨库隔离、表格编辑器和选库失败时停止执行。
- macOS arm64 本地版 `v0.0.28-local.20261224.1549` 构建成功，临时签名、ZIP 解压、DMG 完整性和 SHA-256 校验通过，未发布到 GitHub。

## 剩余风险

未连接真实 MySQL 实例，模拟测试只验证执行顺序、会话和 SQL 传递，未验证目标服务器版本、表约束或脚本写入效果。每个已执行的选库查询页占用一条独立连接，关闭该页后释放。
