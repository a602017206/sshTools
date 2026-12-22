# 修复 UPDATE 等语句执行后结果区空白

## 背景

JDBC 对无结果集的语句返回 affected 和空列。表页曾将其当作未执行，并自动切回表格，用户无法区分执行成功、影响零行和未运行。

## 范围

手动运行后保留编辑器，显示执行状态和耗时。写入显示驱动返回的影响行数，常见 DDL 显示操作成功。存在列时优先显示网格与返回行数。失败或清空后移除旧的成功提示。

## 修改文件

- frontend/src/components/DatabaseTablePanel.svelte、frontend/src/lib/sqlExecution.js
- frontend/test/sqlExecution.test.js、internal/service/jdbc_integration_test.go
- frontend/build/assets/index.js、frontend/build/assets/index.css
- [设计](../../designs/2026-12-21-sql-execution.md)和[实现记录](../../development/2026-12-21-sql-execution.md)

## 验证

- 修改前用 Chrome 和临时 SQLite 内存库复现空白页。修改后同一 UPDATE 依次显示影响 3 行、0 行，错误语句不保留成功提示。验证 CREATE、ALTER、INSERT、DELETE RETURNING、SELECT 空集、DROP 和清空结果。
- 前端 392 项测试和 Vite 生产构建通过。构建仍有现有组件的可访问性和包体积警告。
- go test ./internal/service -v 和 ./scripts/test-jdbc-agent.sh 通过。新增 H2 端到端断言检查相同 UPDATE 两次均无列，影响行数依次为 1 和 0。

## 剩余风险

未连接实际 PostgreSQL 业务库。影响行数遵循驱动口径，未知计数省略。沿用单次调用、单结果协议，未增加多语句分组展示。
