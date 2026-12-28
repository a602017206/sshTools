# 桌面跳板、弱网与大文件回归入口

## 背景

原回归限于直连和较小文件，无法验证真实跳板路径、口令输入、断线后重连和大文件取消。

## 范围

新增可复现的扩展场景，保留原有直连回归。同步说明已验证的桌面功能和限制。

## 修改文件

- `scripts/test-live-ssh.sh`、`scripts/desktop-qa/build.sh`、`scripts/desktop-qa/runner.go.in`。
- `scripts/desktop-ssh/` 下的 `scenarios.js`、`resilience.js`、`fixture.go.in`、`link.go.in`、`target.sh`、`verify-resilience.sh`。
- `README.md`、[验证设计](../../designs/2026-12-28-ssh-resilience.md)和[实测记录](../../development/2026-12-28-ssh-resilience.md)。

## 验证

运行 `./scripts/test-live-ssh.sh --resilience` 和原有 `./scripts/test-live-ssh.sh`。两组均返回 0 并通过目标机独立复核。执行 Bash 和 JavaScript 语法检查，核对构建与包文件。

## 剩余风险

需 macOS 图形会话和本机隔离 Docker 引擎。仅注入测试链路故障，无法模拟所有公网状况。脚本不操作原生文件对话框。
