# SQL 收藏更新、消息草稿与指标刷新

## 背景

反复调试时需要保存对原收藏的更新，切换发送目标还需保留各自输入。只读指标需要定时查看。

## 范围

- 更新 SQL 收藏前预览并核对原名称和内容。发生冲突时拒绝覆盖，操作不会运行 SQL。
- Kafka、RocketMQ 和 RabbitMQ 按连接组件、主题或队列、分区及发送模式保存独立的内存草稿。刷新后按路由定位，切换主题回到模拟模式。
- 搜索服务与 RabbitMQ 指标可手动刷新或选择 5、15、30、60 秒。非活动标签与隐藏窗口暂停，同一时刻只运行一个请求。保留筛选和有效页码，失败提示并保留快照。

## 修改文件

- `frontend/src/components/SqlLibrary.svelte`、`frontend/src/lib/sqlLibrary.js`、`frontend/test/sqlLibrary.test.js`
- `frontend/src/components/workspaces/KafkaWorkspace.svelte`、`frontend/src/components/workspaces/ServiceMetrics.svelte`
- `frontend/e2e/workbench.test.js` 和 `frontend/build/assets/` 对应构建资源

## 验证

前端 490 项、浏览器 11 项通过。Kafka 和 RocketMQ 在修复前能复现跨分区显示旧内容，修复后可恢复各自草稿。检查切换模式、取消发送、收藏更新、指标分页、刷新失败和后台暂停。详见[回归报告](../../development/2026-12-26-workbench-regression.md)。

## 剩余风险

草稿随组件销毁清空，SQL 收藏仍为本机明文。前端对收藏的旧值核对无法提供跨进程原子事务。消息和指标使用浏览器模拟响应，未向实际集群发送消息。
