# SSH 本地端口转发实现记录

## 背景
实现已确认的本地端口转发能力，规则依附当前已连接 SSH 会话。

## 范围
新增会话级内存规则管理和 SSH TCP 转发，监听固定为 127.0.0.1；支持创建、启动、停止、删除、状态查询。关闭 SSH 会话时回收监听器及活动连接。未实现远程转发、SOCKS、配置持久化、自动重连。

## 修改文件
- `internal/ssh/forward.go`、`internal/ssh/forward_test.go`、`internal/ssh/forward_cleanup_test.go`：规则校验、TCP 转发及生命周期测试。
- `internal/ssh/manager.go`：SSH 会话持有转发管理器，并在关闭资源时清理。
- `internal/service/session_forward.go`：确认目标为 SSH 会话并取得规则管理器。
- `app_forward.go`：暴露 Wails 的规则列表、新增、启动、停止、删除方法。
- `frontend/src/components/PortForwardPanel.svelte`、`frontend/src/components/TerminalPanel.svelte`：当前 SSH 会话的管理界面与工具栏入口。
- `docs/designs/2026-11-05-ssh-local-forward.md`：经确认的功能设计。

## 验证
- `go test ./internal/ssh`：通过。
- `go test -race ./internal/ssh -run TestForward`：通过。
- `go test ./internal/service -v`：通过。
- `go test . -run '^$'`：通过应用包编译。
- `cd frontend && npm run build`：通过。
- `cd frontend && node --test test/terminalClipboardContract.test.js test/terminalSelection.test.js test/terminalShortcuts.test.js`：23 项通过。
- 初次前端构建在写入构建资源时遇到工作区沙箱权限限制，使用获批的同一构建命令重试后完成。

## 剩余风险
尚未连接真实 SSH 服务器从桌面客户端进行端到端验收。后端测试覆盖本机 TCP 回环模拟转发、端口冲突、停止释放端口、活动连接关闭和会话清理。前端构建更新了已跟踪的 `frontend/build/assets/index.js` 与 `frontend/build/assets/index.css`；这两项改动与当前构建结果有关，仓库中原有的其他未提交变更未清理或覆盖。
