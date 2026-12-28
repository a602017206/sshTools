# 按 SSH 路由校验主机指纹

## 背景

连接时需要辨别首次访问和服务器身份变化。

## 范围

桌面端在用户认证前展示每一层主机的实际公钥算法和 SHA-256 指纹。按主机及端口路径隔离信任记录，首次拒绝或超时则终止。密钥变更时须人工核对并输入新指纹，本次连接仍终止。自动重连严格校验现有记录。

## 修改文件

`internal/ssh/{client,host_keys,host_keys_test,workbench_test}.go`、`internal/service/{connection_service,session_service,docker_service,tunnel_service}.go`、`internal/api/server.go`、`app.go`、`app_ssh_route.go`、`frontend/src/App.svelte`、`frontend/src/components/SSHHostTrust.svelte`、`frontend/wailsjs/go/main/App.{js,d.ts}`、`README.md`。

## 验证

首次拒绝、人工接受、路径隔离、换钥阻断、确认后下次连接生效的测试通过。双跳桌面回归对照三台 OpenSSH 实例的公钥指纹，并核查替代服务未获用户登录。

## 剩余风险

首次连接需通过独立可信渠道核对。移动端及独立 API 无桌面确认弹窗，单独记录首次所见指纹，后续不接受变化，不共用桌面信任目录。未做移动端实机验证。
