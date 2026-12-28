# 从状态墙回到已有 SSH 终端

## 背景

点击已连接主机卡片时重复登录并创建第二个终端，用户看不到原来的工作现场。

## 范围

卡片传递当前会话 ID，核对资产、连接类型和状态后调用已有标签切换逻辑。没有匹配的连接时仍正常发起连接。保留从资产树另开会话的入口。

## 修改文件

`frontend/src/App.svelte`、`frontend/src/components/OpsDashboard.svelte`、`frontend/src/components/TerminalPanel.svelte`、`scripts/desktop-ssh/scenarios.js`。

## 验证

通过真实 SSH 登录，点击已连接卡片后核对标签数量和活动标签，再从终端写入文件并检查远程结果。也覆盖仅端口可达的卡片、离线卡片和看板偏好保存。

## 剩余风险

同一资产打开多条会话时，返回看板指标所关联的会话。未覆盖点击瞬间远端网络断开的情况。
