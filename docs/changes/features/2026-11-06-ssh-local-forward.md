# SSH 本地端口转发功能变更

## 背景
用户确认新增 SSH 本地端口转发，选择依附已连接 SSH 会话的方案。

## 范围
按确认设计增加会话级本地 TCP 转发规则和管理面板，仅绑定本机回环地址，关闭 SSH 会话时关闭转发连接。完整实现说明见 `docs/development/2026-11-06-ssh-local-forward.md`，设计见 `docs/designs/2026-11-05-ssh-local-forward.md`。

## 修改文件
后端：`internal/ssh/forward.go`、`internal/ssh/forward_test.go`、`internal/ssh/forward_cleanup_test.go`、`internal/ssh/manager.go`、`internal/service/session_forward.go`、`app_forward.go`。
前端：`frontend/src/components/PortForwardPanel.svelte`、`frontend/src/components/TerminalPanel.svelte`。
文档：`docs/designs/2026-11-05-ssh-local-forward.md`、`docs/development/2026-11-06-ssh-local-forward.md`、`docs/plans/2026-11-05-ssh-local-forward.md`。

## 验证
后端 SSH 包及 race 转发测试、service 测试、应用包编译、前端生产构建和 23 项终端剪贴板契约测试均通过。

## 剩余风险
真实服务器和桌面客户端端到端转发尚未手工验收。规则不持久化，SSH 会话断开后需手动重新创建并启动。
