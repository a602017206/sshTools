# 工作区背景透明度和毛玻璃

## 背景

原有主题在打开终端或数据库后被多层实色底板遮住。用户希望在阅读文字的同时看到主题和动效，并能自行调节背景效果。

## 范围

全局设置的外观页新增两组工作区背景调节。终端包括 SSH、本地命令行与容器终端，数据面板包括关系数据库、缓存、搜索、消息、容器管理和隧道。透明度可在 0% 至 100% 调节，模糊半径可在 0 至 32 像素调节。支持实时预览、取消、保存、恢复默认及单组设为不透明。终端默认 24% 和 8 像素，面板默认 16% 和 10 像素。

## 修改文件

- `frontend/src/components/GlobalSettingsDialog.svelte`、`frontend/src/settings/appearance.js` 和 `frontend/src/App.svelte` 增加滑杆、样例、预览与设置同步。
- `frontend/src/components/Terminal.svelte`、`frontend/src/components/TerminalPanel.svelte`、`frontend/src/lib/xtermOptions.js`、`frontend/src/components/workspaces/JsonEditor.svelte`、`frontend/src/styles/app.css` 和 `frontend/src/styles/workspaceThemes.css` 调整视口、终端默认底色和嵌套内容背景。
- `internal/config/config.go` 和 `frontend/wailsjs/go/models.ts` 维护配置与绑定。
- `internal/config/config_test.go`、`frontend/test/appearanceDefaults.test.js` 和 `frontend/test/xtermOptions.test.js` 验证配置、样式与终端选项。
- `frontend/build/assets/` 下的 `index.css`、`index.js`、`workspace.js` 同步生产构建。
- 方案和实现见 `docs/designs/2026-12-23-workspace-glass.md` 和 `docs/development/2026-12-23-workspace-glass.md`。

## 验证

- `go test -v ./internal/service`、`go test ./...` 和 `git diff --check` 均通过。
- 前端 `node --test test/*.test.js` 共 472 项通过。单独执行 `node --test test/terminalClipboardContract.test.js test/terminalSelection.test.js test/terminalShortcuts.test.js` 共 23 项通过。
- 通过本机 Chrome 与模拟 Wails 接口对开发及生产构建检查终端输出、SQL 编辑器和结果表。验证透明底色、独立滤镜、深浅色、标签切换、取消、保存重载、显式零值、恢复默认和窄窗口布局。
- macOS arm64 本地构建 `v0.0.28-local.20261223.1730` 通过临时签名、ZIP 解压、DMG 完整性和 SHA-256 校验。未推送 GitHub。

## 剩余风险

未在原生 WebView 或真实远程连接中逐项验证。高透明度搭配明暗对比强的背景可能降低可读性，较大的模糊半径和持续动效可能增加图形负载。可降低透明度或一键设为不透明。
