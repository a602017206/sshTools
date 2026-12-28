# 重排全局设置与驱动管理

## 背景

原有设置侧栏和驱动分类、列表同时占用固定宽度，运行环境的多组按钮又挤压 Java 路径。用户在常规桌面窗口下难以核对驱动类、连接模板和校验值。

## 范围

- 四个设置入口移至顶部，偏好表单共用固定操作栏。外观加入终端示例，AI 服务商与模型、会话日志、命令提示和状态墙根据可用宽度排布。
- 驱动页调整为上方环境状态、下方目录与详情。分类和数量收入下拉框，窄窗口通过选择框切换驱动。Java 路径、驱动类、连接模板和校验值支持复制。
- 筛选支持中文分类、兼容产品和驱动版本。详情与当前结果联动，空列表不提供安装或卸载按钮。校验失败后的处理按钮只对应原版本。
- 继续使用现有后端接口、轮询周期、安装及卸载确认流程。未修改真实数据库、驱动包和用户配置。

## 修改文件

- `frontend/src/components/` 下的 `GlobalSettingsDialog.svelte`、`JDBCDriverManager.svelte`、`CopilotSettingsSection.svelte` 和 `ui/Dialog.svelte`。
- `frontend/src/lib/jdbcDriverCatalog.js`、`frontend/test/jdbcDriverCatalog.test.js`、`frontend/build/assets/index.js` 和 `frontend/build/assets/index.css`。
- `docs/designs/2026-12-23-settings-layout.md`、`docs/development/2026-12-23-settings-layout.md`。

## 验证

- 前端 468 项测试、`go test ./...`、`git diff --check` 和 Wails macOS arm64 生产构建通过。
- Chrome 模拟绑定检查 320 至 1440 像素宽度、浅色与深色、大字号。复测日志弹窗、复制路径和类名、筛选清空、版本切换、校验失败后换驱动、窄窗口驱动切换及跨页草稿保存。
- 本地版本 `v0.0.28-local.20261223.1639` 已通过签名验证、ZIP 解压比对、DMG 完整性和 SHA-256 校验。保留旧安装包，未创建或推送 Git 标签。

## 剩余风险

界面交互在 Chrome 使用模拟数据复测，未在 macOS 原生 WebView 中实际安装、卸载驱动或切换本机 Java。极长的路径及连接模板会自然换行，窄窗口和短窗口需要纵向滚动。安装包为临时签名，未经 Apple 公证。
