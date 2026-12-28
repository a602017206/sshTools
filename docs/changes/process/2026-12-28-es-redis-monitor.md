# ES 与 Redis 监控回归及本地构建

## 背景

监控依赖实时节点计数、集群授权和 Redis 的运行模式。除模拟异常外，需要在真实桌面应用上核对采样、过滤、跳转和资源读写。

## 范围

为中间件桌面脚本增加单独回归 ES 和 Redis 的选项。原有完整回归入口保留。浏览器回归覆盖分配诊断、刷新失败、手动刷新和跨库跳转。测试使用临时 HOME、随机测试资源及本机回环端口，桌面测试使用生产前端与真实 Wails 绑定。

## 修改文件

- `frontend/e2e/workbench.test.js`
- `scripts/test-live-middleware.sh`、`scripts/desktop-qa/runner.go.in`
- `scripts/desktop-middleware/fixtures.sh`、`scripts/desktop-middleware/scenarios.js`、`scripts/desktop-middleware/verify.sh`
- [功能记录](../features/2026-12-28-es-redis-monitor.md)、[开发与测试入口](../../development/2026-12-28-es-redis-monitor.md)

## 验证

- Redis 7.4 独立实例通过 5 项真实服务测试。桌面端验证 INFO 采样与趋势、定位 DB 1、键树和过滤、集合、Stream、CLI。服务端复核集合条数、过期、跨库、只读保护和待确认数量。
- 另用临时三主节点 Redis Cluster 运行独立桌面场景。界面可见 3 个节点、16,384 个正常槽位及各节点槽位范围，与 CLUSTER INFO 和集群创建时的分配结果一致。
- ES 官方容器镜像下载中断，改用已核对官方 SHA-512 的 Elasticsearch 8.17.10 macOS arm64 发行包，创建仅监听本机回环的临时单节点。初次启动触发默认磁盘保护，改为本次临时进程专用的 8、6、4 GiB 剩余空间阈值后，索引与模板服务测试均通过。桌面验证节点、分片、速率曲线及节点筛选。Dev Tools 自动化先关闭补全浮层，并等待首行选区和运行按钮一致。重测通过选区执行、批量写入、分页、图表、保存查询和模板模拟。服务端复核测试索引已删除，模板已保存。
- 前端 510 项单元测试、14 个浏览器场景通过。复核明暗主题和窄窗口。预览图为模拟响应，避免暴露真实资产。
- 本地 macOS arm64 构建使用已验证的 Vite 资源和未注入桌面测试入口的生产后端。版本为 `v0.0.28-local.20261228.1511`，已校验临时签名、ZIP 完整性、DMG 挂载、两包主程序一致性和 SHA-256，未推送 GitHub。

## 剩余风险

ES 多节点切换、未分配诊断和节点权限受限通过模拟接口与逻辑测试覆盖。ES 实测使用单节点。本次分别运行两个服务的桌面场景，未重新运行所有中间件的组合脚本。Redis 三主节点测试没有模拟跨主机故障转移。本地包采用临时签名，未做 Apple 公证。
