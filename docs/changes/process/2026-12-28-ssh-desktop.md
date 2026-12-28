# 增加 SSH 桌面真实实例回归

## 背景

Web 端模拟数据无法验证实际终端输入、文件内容、端口转发和经 SSH 到达 Docker 的通信路径。

## 范围

在临时目录构建带场景脚本的 macOS Wails 应用。用独立 OpenSSH 实例、临时配置、回环端口和限定项目的容器完成界面操作和服务端复核。共用容器场景，保留原有中间件测试入口。

## 修改文件

- `scripts/test-live-ssh.sh` 及 `scripts/desktop-ssh/` 下的 `compose.yml`、`linux.sh`、`probes.sh`、`engine.sh`、`fixture.go.in`、`scenarios.js`、`run.sh`、`verify.sh`。
- `scripts/desktop-qa/build.sh`、`controls.js`、`runner.go.in`、`docker.js` 及 `scripts/desktop-middleware/scenarios.js`。
- [设计](../../designs/2026-12-27-ssh-desktop.md)和[执行记录](../../development/2026-12-28-ssh-desktop.md)。

## 验证

运行 `./scripts/test-live-ssh.sh`。逐项核对远程标记、双向字节、文件模式、看板配置、HTTP 响应、SSH 套接字日志及容器内执行结果。检查 Bash 和三组 WebView 脚本语法，确认测试代码仅注入临时副本。

## 剩余风险

仅在可信且专用的本地 Docker 测试引擎运行。测试中第二个 SSH 实例临时拥有引擎访问能力。未实测系统文件选择器、原生文件剪贴板、跨公网连接和其他操作系统。原有数据库和中间件套件本轮只检查脚本语法。
