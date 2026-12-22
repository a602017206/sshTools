# 独立 SSH 隧道连接功能变更

## 背景
原端口转发依附已连接的 SSH 终端会话，关闭终端即失效，也无法在不开终端时使用。用户确认重构为独立「SSH 隧道」连接类型，并要求同时考虑远程转发与 SOCKS5。

## 范围
- 隧道成为与 SSH、数据库、Docker 并列的独立连接类型，配置持久化，运行状态不持久化。
- 一个隧道支持多条规则，覆盖本地转发、远程转发、SOCKS5 三种类型，可整条启停也可单条启停。
- 启动隧道时由后端建立独立后台 SSH 连接，不需要打开终端；默认手动启动，不自动重连。
- 新增、编辑改为独立弹窗，运行管理改为独立标签页；移除终端工具栏的旧端口转发入口。
- 不含 UDP 转发、SOCKS5 认证、开机自启、按应用分流与流量统计。

设计与计划：`docs/superpowers/specs/2026-11-06-tunnel-connection-design.md`、`docs/plans/2026-11-06-tunnel-connection.md`。实现细节：`docs/development/2026-11-06-tunnel-connection.md`。

## 修改文件
后端：`internal/config/tunnel.go`、`internal/config/config.go`、`internal/ssh/client.go`、`internal/tunnel/*`、`internal/service/tunnel_service.go`、`app_tunnel.go`、`app.go`；删除会话级转发相关文件。
前端：`frontend/src/lib/assetDomain.js`、`frontend/src/lib/tunnelRules.js`、`frontend/src/components/TunnelWorkspace.svelte`、`frontend/src/components/AddAssetDialog.svelte`、`frontend/src/components/TerminalPanel.svelte`、`frontend/src/components/AssetList.svelte`、`frontend/src/components/DomainRail.svelte`、`frontend/src/components/icons/DatabaseTypeIcon.svelte`、`frontend/src/lib/sessionTabs.js`、`frontend/src/lib/workspaceTabs.js`、`frontend/src/lib/sessionTabClose.js`、`frontend/src/App.svelte`；删除 `frontend/src/components/PortForwardPanel.svelte`。

## 验证
`go build ./...`、`go vet`、`go test ./internal/ssh ./internal/config ./internal/tunnel ./internal/service`（隧道包另跑 `-race`）、前端 `npm run build`、前端 36 项测试（含三项剪贴板契约与页签关闭测试）全部通过；`wails generate module` 已重新生成绑定。

## 剩余风险
真实 SSH 服务器与桌面端未做端到端验收；远程转发受服务器 `GatewayPorts` 等配置限制，SOCKS5 不支持 UDP 与认证；后台连接断开后规则监听需用户手动停止隧道才会完全释放。
