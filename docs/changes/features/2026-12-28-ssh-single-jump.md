# 桌面 SSH 与 SFTP 支持一台跳板机

## 背景

原生桌面的 SSH 资产没有跳板选项，无法使用只在堡垒机所在网络可达的目标。

## 范围

在 SSH 表单选择已保存的直连 SSH 资产，保存引用。跳板和目标分别认证，测试连接、Shell 和 SFTP 共享相同路径。嵌套和失效引用明确报错。Docker、隧道服务复用关联 SSH 配置时也解析跳板引用。状态墙跳过内网地址的直接探活。

## 修改文件

- `app.go`、`asset_probe.go`、`asset_probe_test.go`、`internal/ssh/client.go`、`internal/ssh/resilience_test.go`。
- `internal/service/` 下的 `ssh_jump.go`、`ssh_jump_test.go`、`connection_service.go`、`session_service.go`、`docker_service.go`、`tunnel_service.go`。
- `frontend/src/components/` 下的 `AddAssetDialog.svelte`、`TerminalPanel.svelte`、`OpsDashboard.svelte`，`frontend/src/lib/assetWall.js`、`frontend/test/assetWall.test.js`、`frontend/wailsjs/go/main/App.js` 和 `App.d.ts`。

## 验证

真实 OpenSSH 目标只在隔离网络可达，应用用密码登录跳板，再用带口令的 Ed25519 密钥认证目标。检查错误、空口令和取消、正确认证、终端和 SFTP，复核登录来源及口令未写入配置。另有 Go 配置校验和看板单元测试。

## 剩余风险

仅单跳。后台隧道与 Docker 不弹出口令框，要求已有可用凭据，未另做二者经两层 SSH 的真实实例测试。沿用项目当前 SSH 主机密钥处理方式，未实现主机指纹校验。
