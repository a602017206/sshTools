# Elasticsearch 检索可视化、集群监控与分词测试

## 背景

原有 Discover 主要依赖手写 DSL 和 JSON 原文，重复排查时需要重新输入查询，无法直接从时间分布和高频值定位文档。集群摘要缺少节点资源、未分配分片的当前决策和字段分析器的验证入口。

## 范围

- Discover 新增结构化筛选、时间分布和高频值图表，支持点击图表继续筛选，可查看实际请求。支持按 Mapping 选择文档列和在本机保存、载入、删除查询。
- 新增集群监控，展示节点资源、活跃分片和未分配分片，支持过滤、分页、跳转索引与按需读取分配诊断。该页只读，手动刷新。
- 索引管理新增分词测试，可以选择默认配置、映射字段或分析器。为诊断和模板复用固定路径的 JSON 请求逻辑，不新增 Wails 绑定。

## 修改文件

- 服务层涉及 `internal/service/native_elasticsearch.go`、`native_elasticsearch_operations.go`、`native_elasticsearch_templates.go`、`native_elasticsearch_diagnostics.go`、`native_elasticsearch_diagnostics_test.go`。
- 前端工作区涉及 `frontend/src/components/workspaces/ElasticsearchWorkspace.svelte`、`ElasticsearchDiscoverTools.svelte`、`ElasticsearchCharts.svelte`、`ElasticsearchMonitor.svelte`、`ElasticsearchAnalyzer.svelte`。
- 查询与回归用例涉及 `frontend/src/lib/nativeDatabaseOperations.js`、`frontend/src/lib/elasticsearchDiscover.js`、`frontend/test/elasticsearchDiscover.test.js`。
- 重新生成 `frontend/build/assets/` 下的 ElasticsearchWorkspace 脚本与样式、入口及相关共享资源。
- [设计记录](../../designs/2026-12-12-elasticsearch-discover-monitoring.md)和[实现与使用说明](../../development/2026-12-12-elasticsearch-discover-monitoring.md)。

## 验证

- `go test ./internal/service -v` 通过，共 224 个顶层测试。`go test ./...` 和 `go vet ./...` 通过。使用 httptest 验证真实 Go 客户端发出的聚合、分片、分配诊断和分词请求，包含异常参数、权限相关错误展示所需的接口错误传递与数值精度。
- 在 `frontend/` 执行 `node --test test/*.test.js src/lib/*.test.js`，384 项全部通过。本轮新增 8 项，涵盖映射类型、时间边界、精度、请求组合、表格与本地存储隔离。
- 无头 Chrome 使用模拟绑定，检查明暗主题、470 像素窗口、筛选与图表联动、翻页、跨搜索选择显示列、查询保存并重新载入、分片筛选和读取失败、分配诊断、跳转索引、字段与分析器分词。回归原有模板编辑和消息工作区。
- `npm run build` 完成生产构建及 JDBC Agent 暂存。`wails build -s -skipbindings -m -nosyncgomod -nopackage -o AHaSSHTools-DBCheck` 复用现有绑定与新前端资源，macOS arm64 编译通过。

## 剩余风险

未接入真实业务集群，实际权限、集群版本、映射和可用分析器可能不同。高频值统计可能存在误差。分片响应超过 4 MiB 需按索引读取。主动保存的查询以明文存于本机，不能用于保管敏感值。未制作签名分发包。
