# 双跳 SSH 桌面实测流程

## 背景

需要在真实服务端核实路由来源、身份校验和传输结果，并可复现 SSH 断网及换钥。

## 范围

新增 --multi 场景。临时应用驱动三台 OpenSSH 实例，测试代理只操作入口回环端口。退出后按实例标识清理。

## 修改文件

`scripts/test-live-ssh.sh`、`scripts/desktop-qa/runner.go.in`、`scripts/desktop-ssh/{scenarios.js,resilience.js,multi.js,link.go.in,target.sh,middle.sh,verify-multi.sh}`、`docs/designs/2026-12-28-ssh-route-resume.md`、`docs/development/2026-12-28-ssh-route-resume.md`、`README.md`。

## 验证

直连、单跳、双跳三轮原生桌面场景通过。逐台对照指纹，核对登录来源、命令次数、临时件清理和三份 256 MiB 文件。具体结果见[实测记录](../../development/2026-12-28-ssh-route-resume.md)。

## 剩余风险

需要 macOS 图形会话和专用 Docker 测试环境。通过故障代理注入延迟和断流，未覆盖公网丢包。系统文件选择器由测试路径替代。
