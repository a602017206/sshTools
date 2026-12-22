# 桌面端数据库类型扩展与记录表单

## 背景

日常开发需要连接本地分析库、分布式关系库及数据仓库。原有对象页与表格不便于逐行核对、查看长字段或处理多行 JSON。

## 范围

接入 MariaDB、DuckDB、ClickHouse 独立驱动，提供 TiDB、OceanBase 的 MySQL 模式、Apache Doris、StarRocks、CockroachDB 和 YugabyteDB 的 YSQL 模式。补充分类搜索、共享驱动识别、文件选择、对象导航、表单、长字段编辑和只读能力限制。范围为 Wails 桌面端。

## 修改文件

- 设计与实现分别见 [设计记录](../../designs/2026-12-12-database-profiles-record-editor.md) 和 [实现说明](../../development/2026-12-12-database-profiles-record-editor.md)。
- 后端涉及 `app.go`、`app_jdbc_test.go`、`internal/config/database.go`、`internal/service/` 下的 `jdbc_builtin_manifest.json`、`jdbc_api_models.go`、`jdbc_catalog.go`、`jdbc_managed_gateway.go`、`database_service.go`、`sql_script.go`、对应测试及 `jdbc_profiles_integration_test.go`。运行时涉及 `jdbc-agent/build.gradle`。
- 前端涉及 `frontend/src/App.svelte`、`frontend/src/components/` 下的 `AddAssetDialog.svelte`、`DatabaseTypePicker.svelte`、`icons/DatabaseTypeIcon.svelte`、`JDBCDriverManager.svelte`、`DatabaseSidebarTree.svelte`、`SelectedDatabaseObjects.svelte`、`TableStructurePanel.svelte`、`DatabaseTablePanel.svelte`、`DatabaseRecordForm.svelte`、`DatabaseCellEditor.svelte`。
- 相关逻辑在 `frontend/src/lib/` 的 `jdbcProducts.js`、`databaseTypeCatalog.js`、`databaseTypeIcon.js`、`nativeDatabaseTypes.js`、`databaseObjectTree.js`、`databaseRecord.js`、`tableQueryBuilder.js`、`tableDataMutations.js`。测试在 `frontend/test/jdbcProducts.test.js`。
- Wails 绑定涉及 `frontend/wailsjs/go/main/App.js`、`App.d.ts` 和 `frontend/wailsjs/go/models.ts`。生产资源更新至 `frontend/build/assets/`，驱动包和临时数据未放入源码仓库。

## 验证

- 前端 390 项测试、Go 服务层和全量测试、Go 静态检查、JDBC Agent 测试、H2 端到端与崩溃恢复测试通过。生产前端和 macOS arm64 验证二进制构建成功。
- 核验内置驱动文件及摘要。真实 SQLite 和 DuckDB 驱动通过安装校验、内存模式、中文路径、表与视图、主键、DDL、空值、更新和重连测试。MariaDB、ClickHouse、MySQL 和 PostgreSQL 通过驱动加载与 JDBC 地址识别检查。
- 临时 Chrome 页面使用模拟绑定验证类型选择、共享驱动、空密码、文件路径、侧栏筛选、右键打开、表单跨行编辑、排序后保存、只读限制及深色窄屏。

## 剩余风险

未连接真实远端服务。兼容产品的认证、服务版本、元数据可见性和 DDL 支持需按实际部署验证。分析型网络库的写操作保留在 SQL 编辑器。表单草稿只存于当前工作区，批量保存仍逐条执行。构建保留现有的前端大分块和可访问性提示。
