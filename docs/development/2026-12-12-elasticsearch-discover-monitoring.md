# Elasticsearch 检索分析与诊断使用说明

## 从异常时间段定位文档

1. 打开 Elasticsearch 连接，在 Discover 选择一个索引。可以直接使用已有 DSL，或通过「添加筛选」选字段和条件。可用条件根据当前 Mapping 生成。全文字段支持匹配文本，多字段中的 keyword 子字段适合等值匹配和高频值分析。
2. 在「图表设置」中选择一个日期字段和一个分类字段，例如 @timestamp 和 service.keyword。可只开其中一张图。点击「应用并查询」会回到首页并收起 DSL 编辑器，点击「查询 DSL」可以重新展开。
3. 时间柱按本地时间显示。点击一根柱子会按所选时间段的左闭右开区间查询，点击高频值则按该字段等值查询。筛选条上的叉号可以移除对应条件。更改 DSL 或时间范围后，旧结果上方会提示重新执行。
4. 「显示列」支持选择最多 8 个源文档字段，包括对象子字段。列设置不会重新请求集群。点开一行可以查看原始文档。清空列选择可恢复原文摘要。「原始响应」可核对本次执行的实际请求，包含自动添加的筛选和聚合。
5. 「保存查询」需主动命名。每个连接的每个索引最多保存 30 条，载入只回填草稿，删除需再次确认。数据以明文写入本机 WebView 的 localStorage，不单独保存命中文档、连接密码或请求历史。请勿在 DSL 和筛选中保存敏感值。

## 查询实现与限制

- 检索沿用原生数据库查询绑定，分页起点为 0 至 400，每页最多 100 条。界面筛选通过 [bool 查询](https://www.elastic.co/docs/reference/query-languages/query-dsl/query-dsl-bool-query) 与原始 DSL 组合。数字通过 lossless-json 解析，避免翻页、筛选和载入时舍入长整数。
- 图表随搜索一起向集群提交，使用 [auto_date_histogram](https://www.elastic.co/docs/reference/aggregations/search-aggregations-bucket-autodatehistogram-aggregation) 的 36 个目标时间桶和 [terms](https://www.elastic.co/docs/reference/aggregations/search-aggregations-bucket-terms-aggregation) 的前 5 个值。保留用户的 aggs 或 aggregations，重名时给自动生成的名称追加下划线。翻页复用上次执行的 DSL，避免重复附加筛选。
- 检索范围覆盖匹配查询的文档。使用 post_filter 时需关闭图表，或把条件移入 query.bool.filter。高频值的分布式统计可能近似。nested 字段可显示在表格中，嵌套查询需要自行编写 DSL。数据或权限不足造成 Mapping 读取失败时仍可手动执行 DSL。

## 集群监控

打开「集群监控」会读取集群快照。节点表展示 JVM 堆、CPU、内存、可用磁盘、负载与版本。可手动刷新，没有后台轮询。分片表优先列出未分配的记录，每页 50 条，可按索引请求，按状态、节点或原因筛选。点击索引名可以进入索引管理。

[分片列表](https://www.elastic.co/docs/api/elasticsearch/operation/operation-cat-shards)的上次未分配原因记录了事件。点击未分配行的「分配诊断」可通过 [allocation explain](https://www.elastic.co/docs/api/elasticsearch/operation/operation-cluster-allocation-explain) 查看最新的分配决策、节点限制和原始响应。快照与诊断并非同一时刻，若状态变化可重新刷新。诊断无需提交任何分片变更。

## 分词测试

在「索引管理」选择「分词测试」，选择索引默认、按映射字段或指定分析器，输入文本后点击「开始分词」。界面显示词元、位置、字符区间和类型。测试文本上限为 16 KiB，内容将发送到当前索引的 [Analyze API](https://www.elastic.co/docs/api/elasticsearch/operation/operation-indices-analyze)，不会写入文档。

## 服务接入

复用 ExecuteNativeDatabaseQuery，新增的 parent 值为 shards、allocation 和 analyze。Go 端组装固定请求，对索引、分片编号、分析器参数及文本长度进行校验，读取完整 JSON 的上限为 4 MiB。分片结果过大时可切换到单一索引。模板与诊断共用限量 JSON 请求实现，无需重新生成绑定。
