# 缓存、搜索、消息、容器和隧道工作区增强

## 背景

日常排查需要快速定位键、查找文档字段、复用消息、筛选异常日志和核对转发方向。原界面中这些操作需要逐项展开或手动整理内容。

## 范围

- Redis 新增键前缀分组、已加载键搜索、实例与逻辑库概览、CLI 常用命令、字符串 JSON 格式化和 TTL 预设。
- Elasticsearch 新增全文检索、文档 ID 精确查询、本页查找、字段筛选和可见记录复制。
- Kafka、RabbitMQ、RocketMQ 新增模拟队首预览、分类过滤、消息头查找、无损 JSON 格式化、字节计数和正文草稿复用。
- Docker 新增状态计数、异常筛选、列表排序、前台定时刷新和日志快速检索。
- SSH 隧道按监听端与访问端展示路径，增加组合筛选、地址复制、失败重试和本页状态记录。

## 修改文件

- `frontend/src/components/workspaces/` 下的 `RedisWorkspace.svelte`、`RedisOverview.svelte`、`ElasticsearchWorkspace.svelte`、`DocumentFields.svelte`、`KafkaWorkspace.svelte`。
- `frontend/src/components/` 下的 `RedisKeyEditor.svelte`、`DockerWorkspace.svelte`、`DockerContainerDetail.svelte`、`TunnelWorkspace.svelte`、`TerminalPanel.svelte`、`ui/CopyValue.svelte`、`ui/StatusFilters.svelte`。
- `frontend/src/lib/` 下的 `redisBrowser.js`、`elasticsearchDiscover.js`、`messageDebug.js`、`dockerWorkspace.js`、`dockerLogs.js`、`tunnelRules.js`。
- `frontend/test/operationsWorkspaces.test.js` 和 `frontend/build/assets/` 下重新构建的脚本及样式。
- `docs/designs/2026-12-23-operations-workspaces.md`、`docs/development/2026-12-23-operations-workspaces.md` 和本文。

## 验证

前端 426 项测试通过，包含单独复测的 23 项终端剪贴板、选择与快捷键用例。Chrome 模拟绑定完成五类工作区交互和窄屏深色检查。Wails 生产模式构建成功，核对本地包版本、架构、临时签名、ZIP 解压后的应用签名、DMG 镜像及 SHA-256 校验值。

## 剩余风险

未连接真实业务集群，实例权限、索引映射及后端返回的状态文本可能影响结果。Redis 前缀统计只覆盖已加载的键。日志关键词可能漏掉无异常标识的行。隧道轮询无法捕捉两次采样之间的瞬时变化。此次仅构建 macOS arm64 临时签名包，未经 Apple 公证。
