# 表设计、索引和数据交换工作区

## 背景

常见的表结构和跨库维护操作需要在多个查询页与外部工具之间切换。原设计器已有部分建表和字段变更功能，缺少独立索引管理、明确变更预览和数据交换向导。

## 范围

- 将设计页整理为字段、索引和 SQL 预览。增加字段查找、新表字段排序、MySQL 自增主键、字段注释、DDL 确认和新表标签更新。扩展 SQLite、DuckDB 的可用设计动作。
- 索引支持查看、创建和确认删除，区分普通、唯一、主键与受保护约束，可调整复合索引次序。
- 对象页和表数据页加入导入、导出和数据同步。支持按列导出 CSV、JSON 或 INSERT 脚本，文件导入及按目标主键的单向同步可逐行选择变更。
- JDBC 写入使用参数化语句、事务和预览快照校验。失败后不自动重发。网络库使用单独连接，文件库复用被锁定的会话。调整明暗主题、窄窗口和工具栏布局。

## 修改文件

- [设计记录](../../designs/2026-12-12-database-design-transfer.md)、[实现与使用说明](../../development/2026-12-12-database-design-transfer.md)。
- `frontend/src/components/` 下的 `SelectedDatabaseObjects.svelte`、`DatabaseTablePanel.svelte`、`TableStructurePanel.svelte`、`TableIndexPanel.svelte`、`TableTransferActions.svelte`、`TableTransferDialog.svelte`、`TerminalPanel.svelte` 的数据库标签逻辑。
- `frontend/src/lib/` 下的 `columnTypeOptions.js`、`tableDesign.js`、`tableAlterSQL.js`、`tableDefinitionSQL.js`、`tableIndexes.js`、`tableTransfer.js`、`tableDataMutations.js`、`tableScript.js`，以及 `frontend/test/tableScript.test.js`、 `frontend/test/tableDesignIndexes.test.js`、`frontend/test/tableTransfer.test.js`。
- `app_table_transfer.go`、`frontend/wailsjs/go/main/App.js`、`frontend/wailsjs/go/main/App.d.ts`、`frontend/build/assets/` 的构建产物。
- `internal/service/` 下的 `table_file.go`、`table_transfer.go`、对应单测和 `jdbc_profiles_integration_test.go`。协议生成文件为 `jdbcproto/jdbc_agent.pb.go` 和 `jdbcproto/jdbc_agent_grpc.pb.go`。
- `jdbc-agent/src/main/proto/jdbc_agent.proto`、`jdbc-agent/src/main/java/com/sshtools/jdbcagent/QueryServiceImpl.java` 和 `TableWriter.java`。

## 验证

- 前端 405 项测试通过，单独运行终端剪贴板、选择和快捷键契约测试 23 项通过。
- `go test ./internal/service -v`、`go test ./...`、`go vet ./...` 通过。模拟网络库丢失写入响应，验证仅写入一次、未重启重放、临时写入连接已关闭。
- `./scripts/test-jdbc-agent.sh` 覆盖 Gradle 测试、Agent 构建、H2 端到端和崩溃恢复。真实文件驱动测试通过，验证 SQLite 与 DuckDB 的字段、索引变更、主键冲突回滚、过期原值拒写、重开文件与从 SQLite 到 DuckDB 的混合新增和更新。
- 临时 Vite 页面配合模拟 Wails 绑定，在无头 Chrome 验证对象页、建表、取消与确认、复合唯一索引、映射、按列导出、差异筛选、取消勾选、失败后重新预览以及暗色窄窗口。
- 浏览器验证切换 SQL 输出方言、指定目标表名和取消勾选列。临时 SQLite 内存库实际执行导出的 INSERT 并比对长整数文本、单引号、中文换行、空字符串和 NULL，内容一致。
- `cd frontend && npm run build` 暂存新 Agent 成功，Wails 编译 darwin/arm64 验证版成功。未执行分发签名与发布。

## 剩余风险

直接联调范围为临时 H2、SQLite、DuckDB。其余数据库、各版本兼容模式和原生文件对话框仍需实机验证。每批最多 5,000 行，文件最多 8 MiB，写入请求最多 3 MiB。比对和写入不锁定来源，不删除目标独有记录。DDL 和非事务表可能部分生效。
