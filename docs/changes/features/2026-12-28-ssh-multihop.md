# 桌面 SSH 多跳连接

## 背景

原先只能通过一台直连跳板机访问内网。

## 范围

允许保存逐层引用的 SSH 资产，按入口至目标的顺序展示路径和收集凭据。限制为八台跳板机，拒绝循环、非 SSH 资产和缺失引用。终端、SFTP、连接测试、隧道和 Docker 的 SSH 连接共用路由解析。

## 修改文件

`app.go`、`app_ssh_route.go`、`internal/service/{connection_service,ssh_jump,ssh_jump_test,docker_service,tunnel_service}.go`、`internal/ssh/client.go`、`frontend/src/components/{AddAssetDialog,TerminalPanel}.svelte`、`frontend/src/lib/sshRoute.js`、`frontend/test/sshRoute.test.js`、`frontend/wailsjs/go/main/App.{js,d.ts}`、`README.md`。

## 验证

多跳路径、循环和深度边界测试通过。真实双跳桌面登录使用两层密码认证和带口令的目标私钥，服务端日志核对来源。

## 剩余风险

实机验证到两台跳板机。后台隧道和 Docker 仍需上游具备非交互可用的凭据。
