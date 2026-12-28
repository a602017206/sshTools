# SSH 启动、分屏与命令提示

## 背景

频繁切换服务器时，用户需要并排观察输出、确认当前输入目标，还需要在不打断输入的情况下检索运维命令。

## 范围

新增快速查找、再开会话、横纵双窗与比例复位。提供 36 条分平台模板、收藏、参数检查和独立的入口开关。保留原有终端复制粘贴和历史补全。

## 修改文件

- `frontend/src/components/` 下的 `TerminalPanel.svelte`、`Terminal.svelte`、`SshStart.svelte`、`OperationsCommands.svelte`、`GlobalSettingsDialog.svelte`。
- `frontend/src/App.svelte`、`frontend/src/lib/operationsCommands.js`、`frontend/src/settings/appearance.js`、`frontend/test/operationsCommands.test.js`。
- `internal/config/config.go`、`internal/config/config_test.go`、`frontend/wailsjs/go/models.ts`、`frontend/build/assets/index.js` 和 `index.css`。

参见[工作台设计](../../designs/2026-12-26-operations-workbench.md)和[实现与验证记录](../../development/2026-12-26-operations-workbench.md)。

## 验证

模拟两个本地会话，验证切换分栏后端口命令仅写入当前目标一次、不附加回车，隐藏开关立即生效。命令参数与平台检索测试通过，单独运行的终端剪贴板测试 23 项全部通过。

## 剩余风险

远程平台默认显示 Linux，其他系统需手动切换。主机工具、驱动和权限可能不足。填入前应确认当前程序处在普通命令行。
