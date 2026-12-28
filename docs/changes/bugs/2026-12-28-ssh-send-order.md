# 修复 SSH 连续输入的回车乱序

## 背景

桌面实测连续输入并提交时，曾出现回车先于命令到达远端，下一条 exit 拼在上条命令的目标文件名后。

## 范围

在终端面板按会话串行提交 SSH 键入、批量输入和二进制数据。写入失败后放弃已排队的后续输入，不影响其他会话。不改变终端快捷键及剪贴板逻辑。

## 修改文件

`frontend/src/components/TerminalPanel.svelte`、`frontend/src/lib/sshInputQueue.js`、`frontend/test/sshInputQueue.test.js`、`scripts/desktop-ssh/resilience.js`。

## 验证

单元测试验证跨会话互不阻塞、回车顺序以及失败后丢弃旧输入。桌面通过真实 SSH 逐行写入编号并独立检查。终端剪贴板、选择和快捷键契约共 23 项通过。

## 剩余风险

本次覆盖终端面板的输入通路，未覆盖第三方组件单独发起的命令。
