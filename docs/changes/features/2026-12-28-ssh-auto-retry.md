# 按连接启用断线自动重连

## 背景

中断后只能手动再次登录，弱网下需反复输入密钥口令。

## 范围

默认关闭。仅成功建立过的 SSH 会话意外断线时在原标签重试，间隔依次为 2、4、8、16、30 秒。停止、正常退出、认证或主机身份异常后不再自动发起连接。认证资料仅在会话内复用，旧输入不重放。

## 修改文件

`app.go`、`app_ssh_route.go`、`frontend/src/components/{AddAssetDialog,TerminalPanel}.svelte`、`frontend/src/lib/sshRoute.js`、`frontend/wailsjs/go/main/App.{js,d.ts}`、`README.md`。

## 验证

双跳实测首轮失败后恢复，检查同一标签、新 Shell 进程号、命令次数、停止重试、换钥中止和正常退出。

## 剩余风险

新 Shell 无法恢复远端已中断的进程和交互状态。退避不包含网络握手本身的耗时。
