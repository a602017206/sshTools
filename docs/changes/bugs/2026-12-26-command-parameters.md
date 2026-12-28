# 命令参数清空后保留空值

## 背景

在常用命令中删除端口后，预览逻辑会再次取示例端口，仍然允许复制命令。

## 范围

仅在参数尚未初始化时使用示例值。明确清空的输入交给原有校验逻辑处理。

## 修改文件

- `frontend/src/components/OperationsCommands.svelte`
- `frontend/e2e/workbench.test.js`
- `frontend/build/assets/index.js`

## 验证

浏览器回归清空参数后禁止复制，并验证分屏命令填入不附带回车。前端 490 项测试通过，终端剪贴板相关 23 项单独复跑通过。

## 剩余风险

浏览器记录模拟终端调用，未向真实主机发送命令。
