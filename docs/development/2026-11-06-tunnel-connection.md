# 独立 SSH 隧道连接实现记录

## 背景
按已确认设计，把端口转发从「依附 SSH 终端会话」重构为独立「SSH 隧道」连接类型，无需打开终端即可启动转发，并同时支持本地转发、远程转发与 SOCKS5。

## 范围
- 隧道是可保存的独立连接（`type: "tunnel"`），配置持久化在 `~/.sshtools/config.json`，运行状态不持久化。
- 一个隧道可包含多条规则，共享一条独立后台 SSH 连接；每条规则可单独启停。
- 新增三处前端接入：资产域「隧道」、新增/编辑弹窗中的隧道表单、独立管理标签页。
- 移除原先终端工具栏的会话内嵌转发面板，避免两套入口并存。
- 未实现 UDP 转发、SOCKS5 认证、自动重连、开机自启、流量统计。

## 修改文件
后端：
- `internal/config/tunnel.go`、`internal/config/tunnel_test.go`：规则类型、校验（类型、端口、必填、重复监听、重复 ID）。
- `internal/config/config.go`：`ConnectionConfig` 增加 `tunnel_rules`；新增仅内存使用、不参与序列化的 `TunnelPassword`。
- `internal/ssh/client.go`：新增 `Client.Listen`，用于远程转发在服务器侧监听。
- `internal/tunnel/engine.go`、`engine_test.go`：规则引擎（本地监听、双向转发、活动连接跟踪、停止释放）。
- `internal/tunnel/socks5.go`、`socks5_test.go`：SOCKS5 无认证握手、仅 CONNECT、IPv4/域名/IPv6、失败回复码。
- `internal/tunnel/runtime.go`、`runtime_test.go`：按隧道 ID 管理后台 SSH 连接与规则引擎，单条规则失败隔离。
- `internal/service/tunnel_service.go`、`tunnel_service_test.go`：解析隧道与关联 SSH 服务器、回填凭据、状态查询。
- `app_tunnel.go`：Wails 导出 `StartTunnel`、`StopTunnel`、`StartTunnelRule`、`StopTunnelRule`、`GetTunnelStatus`。
- `app.go`：接入隧道服务、退出时 `CloseAll`、更新/删除隧道前先停止。
- 删除：`app_forward.go`、`internal/service/session_forward.go`、`internal/ssh/forward.go` 及其会话级测试，`internal/ssh/manager.go` 去掉会话级转发字段与清理。

前端：
- `frontend/src/lib/assetDomain.js`、`components/DomainRail.svelte`、`components/icons/DatabaseTypeIcon.svelte`：新增隧道域与图标。
- `frontend/src/lib/tunnelRules.js`、`frontend/test/tunnelRules.test.js`：规则默认值、校验、负载映射与状态文案。
- `frontend/src/components/AddAssetDialog.svelte`：类型选择新增「隧道」，表单含服务器下拉与规则编辑器，编辑回填、保存与隐藏无关字段。
- `frontend/src/components/TunnelWorkspace.svelte`：独立管理标签页，整体启停、单条规则启停、复制监听地址、状态轮询。
- `frontend/src/components/TerminalPanel.svelte`：`openTunnelSession` 注册 `type: "tunnel"` 会话并渲染管理视图；移除旧端口转发按钮与面板。
- `frontend/src/lib/sessionTabs.js`、`frontend/src/lib/workspaceTabs.js`、`frontend/src/App.svelte`、`frontend/src/components/AssetList.svelte`：隧道模式、页签标题、资产映射与展示；资产搜索对缺失的 host/username 做空值保护。
- `frontend/src/lib/sessionTabClose.js`、`frontend/test/sessionTabClose.test.js`：关闭隧道页签不弹出会话关闭确认，并提示转发会继续运行；`TerminalPanel` 关闭隧道页签时不调用 `CloseSSH`。
- 删除：`frontend/src/components/PortForwardPanel.svelte`。
- `frontend/wailsjs/**`：由 `wails generate module` 重新生成，包含隧道方法与模型。

## 验证
- `go build ./...`：通过。
- `go test ./internal/ssh ./internal/config ./internal/tunnel ./internal/service`：通过；`internal/tunnel` 另用 `-race` 运行通过。
- `cd frontend && npm run build`：通过。
- `cd frontend && node --test test/tunnelRules.test.js test/sessionTabClose.test.js test/terminalClipboardContract.test.js test/terminalSelection.test.js test/terminalShortcuts.test.js`：36 项全部通过。
- `go vet ./internal/tunnel ./internal/config ./internal/service .`：通过。
- `wails generate module`：前端绑定新增隧道方法与模型，确认 `StartTunnel`、`GetTunnelStatus`、`TunnelRule`、`TunnelState` 均已生成。
- 未修改终端复制粘贴受保护区域；契约测试通过。

## 剩余风险
- 未连接真实 SSH 服务器做端到端验收：三种规则的真实转发、远程转发的 `GatewayPorts` 限制、SOCKS5 在各客户端的兼容性都未实测。
- 后台 SSH 连接断开目前只体现在状态里，规则监听会残留至用户停止隧道或应用退出；自动重连/自动清理未纳入本次范围。
- 隧道凭据复用 SSH 服务器已保存的密码或密钥；密码未保存时启动会直接报错，需用户先保存密码。
