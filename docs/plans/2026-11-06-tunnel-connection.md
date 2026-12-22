# 独立 SSH 隧道连接实施计划

> 规格：`docs/superpowers/specs/2026-11-06-tunnel-connection-design.md`

**目标：** 把端口转发重构为独立「SSH 隧道」连接类型，支持本地转发、远程转发、SOCKS5，无需打开终端即可启动。

**架构：** 配置持久化在现有 `config.json` 的 `ConnectionConfig` 上；后端新增隧道运行时，按隧道 ID 维护一条后台 SSH 连接与多条规则监听；前端在资产域、新增弹窗、独立管理标签页三处接入。

**技术栈：** Go、`golang.org/x/crypto/ssh`（已含）、Wails bindings、Svelte。不新增依赖。

---

## 任务一：配置模型与规则校验

**文件**
- 修改：`internal/config/config.go`
- 新增：`internal/config/tunnel.go`
- 新增：`internal/config/tunnel_test.go`

**步骤**
1. 在 `internal/config/tunnel.go` 定义 `TunnelRule`（`id`、`kind`、`name`、`listen_host`、`listen_port`、`target_host`、`target_port`）与 `ValidateTunnelRules`：种类合法、端口 1–65535、必要字段非空、同一隧道内 `listen_host:listen_port` 不重复。
2. 在 `ConnectionConfig` 增加 `TunnelRules []TunnelRule`（`json:"tunnel_rules,omitempty"`）。
3. 先写测试：合法三类型规则通过；非法 kind、越界端口、空目标、重复监听被拒；旧配置 JSON（无该字段）能正常反序列化。
4. 运行 `go test ./internal/config`。

## 任务二：通用规则引擎（本地 + SOCKS5 监听侧）

**文件**
- 重写：`internal/ssh/forward.go` → 拆分出 `internal/tunnel/engine.go`
- 新增：`internal/tunnel/engine_test.go`
- 删除：`internal/ssh/forward.go`、`internal/ssh/forward_test.go`、`internal/ssh/forward_cleanup_test.go`

**步骤**
1. 把现有监听、双向 pipe、活动连接跟踪、停止释放端口行为迁到 `internal/tunnel`，改成按规则 ID 管理。
2. 本地转发监听本机，`Dial("tcp", target)` 经 SSH 转发。
3. 远程转发调用 `Client.Listen("tcp", listenAddr)`，对每个远端连接连 `target`，复用同一 pipe。
4. 保留既有测试语义：字节往返、端口冲突、停止释放端口、关闭活动连接、关闭后不得启动。
5. 运行 `go test ./internal/tunnel`。

## 任务三：SOCKS5

**文件**
- 新增：`internal/tunnel/socks5.go`
- 新增：`internal/tunnel/socks5_test.go`

**步骤**
1. 实现握手：仅 `0x00` 无认证；版本非 5、无可用方法返回失败。
2. 仅接受 `CONNECT`（`0x01`）；`BIND`、`UDP ASSOCIATE` 返回 `0x07` 不支持命令。
3. 地址解析支持 IPv4、域名、IPv6；域名原样交给 SSH 侧解析。
4. 目标连接成功后回 `0x00` 成功，失败映射 `0x04`/`0x05` 等回复码并关闭连接，监听器不退出。
5. 测试用 net.Pipe 或本机回环模拟：成功握手 + CONNECT + 数据往返、拒绝 BIND、错误方法。
6. 运行 `go test ./internal/tunnel`。

## 任务四：隧道运行时

**文件**
- 新增：`internal/tunnel/runtime.go`
- 新增：`internal/tunnel/runtime_test.go`
- 新增：`internal/service/tunnel_service.go`
- 新增：`internal/service/tunnel_service_test.go`

**步骤**
1. `Runtime` 按隧道 ID 保存：后台 `*ssh.Client`、规则状态、活动连接集合、整体状态与错误。
2. `StartTunnel(tunnelID, sshConfig)`：无终端地建立 SSH 连接；失败返回可读错误。
3. `StartRule`/`StopRule` 单条启停；失败只写该规则错误。
4. `StopTunnel` 关闭全部监听、活动连接与 SSH 客户端；`CloseAll` 供应用退出使用。
5. 后台连接断开时标记断开并停止规则，保留配置。
6. `TunnelService` 负责：从配置读取隧道、解析关联 SSH 连接、从 `CredentialStore` 取密码或按 `key_path` 取密钥、调用 Runtime；对已删除隧道返回明确错误。
7. 测试覆盖整条隧道启停、单条规则失败隔离、二次启动、停止后端口释放。
8. 运行 `go test ./internal/tunnel ./internal/service`。

## 任务五：接线 `App`、移除会话级入口

**文件**
- 删除：`app_forward.go`、`internal/service/session_forward.go`、`frontend/src/components/PortForwardPanel.svelte`
- 修改：`internal/ssh/manager.go`（去掉 `Forwards` 字段与关闭清理）
- 修改：`frontend/src/components/TerminalPanel.svelte`（移除端口转发按钮、面板、`showingForwardSession`）
- 新增：`app_tunnel.go`（`StartTunnel`、`StopTunnel`、`StartTunnelRule`、`StopTunnelRule`、`GetTunnelStatus`）
- 修改：`app.go` 退出流程调用 `tunnelService.CloseAll()`

**步骤**
1. 新增 Wails 导出方法，返回结构与前端字段一一对应（含每条规则状态、错误、监听地址）。
2. 应用关闭统一回收隧道。
3. 移除会话级挂载与面板，消除死代码。
4. 运行 `go build ./...`、`go test ./internal/ssh ./internal/service`。

## 任务六：前端资产域与新增弹窗

**文件**
- 修改：`frontend/src/lib/assetDomain.js`（新增 `tunnel` 域与解析分支）
- 修改：`frontend/src/components/DomainRail.svelte`（新增隧道图标与标签）
- 修改：`frontend/src/components/AddAssetDialog.svelte`（类型选择器加「SSH 隧道」，服务器下拉 + 规则编辑器）
- 新增：`frontend/src/lib/tunnelRules.js`（纯函数：默认规则、校验、与后端字段映射、状态文案）
- 新增：`frontend/test/tunnelRules.test.js`

**步骤**
1. 纯函数先写测试：新增默认规则、按类型切换必填项、端口与重复监听校验、保存负载映射。
2. 弹窗中隧道表单只在 `assetType === 'tunnel'` 显示；保存时至少一条规则。
3. 运行 `cd frontend && node --test test/tunnelRules.test.js`。

## 任务七：隧道管理标签页

**文件**
- 新增：`frontend/src/components/TunnelWorkspace.svelte`
- 修改：`frontend/src/components/TerminalPanel.svelte`（`openTunnelSession` 注册 `type: 'tunnel'` 会话）
- 修改：`frontend/src/App.svelte`（双击隧道资产时打开管理标签页，编辑/删除前先停止）

**步骤**
1. 复用 Docker 资产的“资产 → 标签页”打开方式，注册 `type: 'tunnel'` 会话。
2. 面板显示后台连接状态、整体启动/停止、每条规则启停与错误、监听地址与复制提示。
3. 关闭标签页不停止隧道。
4. 编辑/删除运行中的隧道先提示并停止。

## 任务八：验证、文档与发布说明

**文件**
- 新增：`docs/development/2026-11-06-tunnel-connection.md`
- 新增：`docs/changes/features/2026-11-06-tunnel-connection.md`
- 修改：`.github/workflows/release.yml`（只追加隧道更新内容）

**步骤**
1. 运行 `go test ./internal/config ./internal/tunnel ./internal/service -v`、`go test ./...`。
2. 运行 `cd frontend && npm run build` 与三项剪贴板契约测试。
3. 手工验收不打开终端启动三种规则；无法完成时在实现记录写明未验证项。
4. 按仓库规则写中文变更文档与实现记录，并在发布说明中追加本次内容，不改动既有条目。
