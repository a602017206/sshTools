# 工作台风格和可选动效

## 背景

原有明暗模式搭配强调色时，背景和面板的变化有限。期望整体风格有明显区别，同时保留安静、稳定的工作环境。

## 范围

全局设置的外观页增加经典、极光、山岚、蓝图和落日，支持深浅预览。顶栏、侧栏、标签区、输入控件和面板共同应用所选配色。动效可独立保存，默认关闭，兼容系统和应用减少动画偏好。已启用的自定义背景图片优先。恢复默认只影响外观。终端独立配色和剪贴板逻辑保持原样。

## 修改文件

- `frontend/src/components/WorkspaceScene.svelte`、`frontend/src/styles/workspaceThemes.css`、`frontend/src/styles/app.css` 和 `frontend/src/main.js` 接入背景与主题变量。
- `frontend/src/components/GlobalSettingsDialog.svelte`、`frontend/src/App.svelte` 和 `frontend/src/settings/appearance.js` 实现选择、预览与恢复。
- `internal/config/config.go`、`frontend/wailsjs/go/models.ts` 保存风格与开关。
- `frontend/test/appearanceDefaults.test.js` 和 `internal/config/config_test.go` 覆盖默认值、兼容与持久化。
- `frontend/build/assets/index.js`、`frontend/build/assets/index.css` 同步生产资源。
- 方案和接入记录分别位于 `docs/designs/2026-12-23-workspace-themes.md` 和 `docs/development/2026-12-23-workspace-themes.md`。

## 验证

- `go test -v ./internal/service`、`go test ./...` 通过，包含旧配置加载和新配置写盘重读。
- 在 `frontend` 运行 `node --test test/*.test.js`，470 项通过。单独运行终端剪贴板、选区和快捷键测试，23 项通过。
- 用本机 Chrome 和模拟 Wails 接口对开发与生产构建检查五套风格、明暗切换、动效启停、两种减少动画设置、取消、保存后重载、恢复默认、自定义图片和窄窗口。设置内容在 510 像素宽窗口下无横向溢出。
- `git diff --check` 通过。隔离构建 macOS arm64 本地版本 `v0.0.28-local.20261223.1715`，应用临时签名、ZIP 解压与签名校验、DMG 校验及两份 SHA-256 校验通过。未推送标签。

## 剩余风险

未在原生 WebView 中逐一检查实际连接和多屏场景。不同 WebView 的模糊、渐变和动画性能可能有差异。工作区被终端或表格铺满时，主题背景主要透过侧栏和边缘可见。
