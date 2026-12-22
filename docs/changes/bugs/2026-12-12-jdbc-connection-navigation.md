# 数据库连接默认值与对象导航修复

## 背景

新建窗口可能提前更新请求标记，从数据库分组打开仍显示 SSH。驱动管理缺失分类，测试连接未沿用选择的驱动版本。本地文件连接可能提示输入密码。资产侧栏重复加载库列表，右键打开表时可能先清空菜单再读取表名。

## 范围

在同一轮更新中先处理打开请求和克隆数据，再更新标记。连接测试按指定版本解析驱动。文件库跳过网络凭据，分离文件路径与 SQL 限定名。由对象树统一加载库列表，刷新后忽略旧响应。先确定目标表再关闭菜单，补齐侧栏单独展开时的工作区激活。

## 修改文件

- `frontend/src/App.svelte`，`frontend/src/components/` 下的 `AddAssetDialog.svelte`、`AssetList.svelte`、`DatabaseSidebarTree.svelte`、`SelectedDatabaseObjects.svelte`、`JDBCDriverManager.svelte`，`frontend/src/lib/` 下的 `jdbcProducts.js`、`nativeDatabaseTypes.js`、`tableQueryBuilder.js`，`frontend/test/jdbcProducts.test.js` 和前端构建产物。
- `internal/service/jdbc_api_models.go`、`jdbc_catalog.go`、`jdbc_catalog_test.go`、`database_service.go`、`database_service_test.go`、`jdbc_managed_gateway.go`、`jdbc_managed_gateway_test.go`、`frontend/wailsjs/go/models.ts`。

## 验证

通过 390 项前端测试、Go 全量测试、静态检查、前端构建和 Wails macOS arm64 编译。使用临时 Chrome 页面模拟从关闭状态打开数据库新建窗口，检查选定驱动、文件连接、空密码保留用户名、侧栏刷新、双击和右键打开表。SQLite 与 DuckDB 临时库通过实际驱动安装、读写及重连测试。

## 剩余风险

浏览器使用模拟绑定，未在桌面系统选择器内人工选择真实用户文件。全仓 `git diff --check` 仍报告原有 `frontend/wailsjs/go/models.ts` 的 10 处空行尾部空白，未对其他生成模型进行格式化。
