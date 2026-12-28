# 分隔条点按跳动和拖动偏移修复

## 背景

资产列表的分隔条直接把窗口坐标写入宽度，鼠标轻微移动时会把导航栏及外边距重复计入。按下折叠按钮时，原有缩放样式还会覆盖居中的位移。其他分栏存在窗口坐标依赖、鼠标捕获未释放或窄窗口起拖不准的问题。

## 范围

统一资产列表、AI 助手、会话工具、数据库对象查看栏、数据库编辑与结果区、原生数据源资源栏、Docker 详情的分隔条。采用相对位移和微动阈值，区分折叠和拖动区域，保留双击复位并支持键盘调整。窄窗口下给中间工作区保留 300 像素，空间不足时可横向滚动。未修改终端输入、剪贴板和业务连接逻辑。

## 修改文件

- 主界面与公共样式涉及 `frontend/src/App.svelte`、`frontend/src/styles/app.css`、`frontend/src/lib/paneResize.js` 和 `frontend/src/components/ui/PanelDivider.svelte`。
- 工作区涉及 `frontend/src/components/` 下的 `DatabasePanel.svelte`、`SelectedDatabaseObjects.svelte`、`DockerWorkspace.svelte` 和 `workspaces/ResourceBrowser.svelte`。
- 新增 `frontend/test/paneResize.test.js`，同步 `frontend/build/assets/` 生产资源。设计和复测说明分别见 `docs/designs/2026-12-23-pane-resize.md` 与 `docs/development/2026-12-23-pane-resize.md`。

## 验证

- Chrome 模拟绑定复测。鼠标向右移动 1 像素，旧版栏宽从 260 变成 323，修复后保持 260。向右拖动 39 像素，分隔条从 322 移至 361。折叠按钮按下和松开前的边界框一致。
- 验证双击、键盘、失焦、取消、收起和展开、工具并排显示、资源与容器宽度受限后的反向拖动、对象查看栏和编辑区上下拖动。1024 像素宽窗口同时打开多个工具时中间区域宽度为 300 像素。
- 前端 460 项测试、单独执行的终端剪贴板相关 23 项测试、`go test ./...`、`git diff --check` 和 Wails macOS arm64 生产构建均通过。
- 本地包 `v0.0.28-local.20261223.1514` 已完成签名验证、ZIP 解压比对、DMG 完整性和 SHA-256 校验。未创建或推送 Git 标签。

## 剩余风险

在 Chrome 使用模拟绑定检查布局，未在 macOS 原生 WebView 用真实 SSH 会话或触控笔复测。多个面板合计宽度超出窗口时可能需要横向滚动。本地应用使用临时签名，未经 Apple 公证。
