# 分栏布局记忆与双击复位

## 背景

部分分栏只在当前组件中保留尺寸，切换标签或重新进入页面后就会丢失。资产栏还会被启动时异步加载的旧设置覆盖。

## 范围

- 记住资产列表、会话工具、AI 助手、数据库对象查看栏、容器详情宽度及数据库编辑和结果区比例。同类标签共享偏好。ES 索引、模板、Kafka、RabbitMQ 和 RocketMQ 资源栏分别保存。
- 新建查询、表格 SQL、Redis CLI、ES 的查询 DSL、模板、索引设置和文档以及消息体编辑器增加底部分隔条，分别记住高度。双击只还原当前分栏，重启后保持复位结果。
- 偏好保存在本机。折叠和窗口缩放不覆盖手动尺寸。普通文本框和数据表列宽保持原行为。

## 修改文件

- `frontend/src/` 下的 `stores.js`、`stores/copilot.js`、`App.svelte` 和 `lib/paneResize.js`。
- `frontend/src/components/` 下的 `ui/EditorPane.svelte`、`DatabasePanel.svelte`、`SelectedDatabaseObjects.svelte`、`DockerWorkspace.svelte`、`QuerySqlEditor.svelte`。
- `frontend/src/components/workspaces/` 下的 `ResourceBrowser.svelte`、`ElasticsearchWorkspace.svelte`、`ElasticsearchTemplates.svelte`、`KafkaWorkspace.svelte`、`RedisConsole.svelte`、`JsonEditor.svelte`。
- `frontend/test/paneLayout.test.js`、`frontend/test/paneResize.test.js`、`frontend/build/assets/`。设计和复测说明见 `docs/designs/2026-12-23-pane-layout.md` 和 `docs/development/2026-12-23-pane-layout.md`。

## 验证

- 前端 466 项测试通过，单独复跑终端剪贴板相关 23 项测试通过。`go test ./...`、`git diff --check` 和 Wails macOS arm64 生产构建通过。
- 使用模拟绑定和同一 Chrome 用户目录，两次关闭并重启浏览器。资产、AI 和会话工具栏首次恢复到 300、333、351 像素，双击复位后重启恢复到 260、360、320 像素。
- 重新挂载 ES、Kafka、Docker、两种 SQL、Redis CLI 和查询 DSL，检查尺寸恢复与隔离。窗口变矮时 SQL 编辑器由 268 像素临时缩至 100 像素，恢复窗口后回到 268 像素。另检查了数据库对象查看栏和编辑区比例的拖动。
- 本地包 `v0.0.28-local.20261223.1550` 已通过签名校验、ZIP 解压比对、DMG 完整性检查和 SHA-256 校验。未创建或推送 Git 标签。

## 剩余风险

浏览器复测使用模拟数据，未在原生 WebView 中连接真实服务复测。清除应用本机存储会清除布局偏好，存储不可写时只能在当前运行期间保留。安装包使用临时签名，未经 Apple 公证。
