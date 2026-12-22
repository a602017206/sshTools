# 消息与数据库工作区实现记录

## 接入方式

本次改动面向 Go / Wails / Svelte 桌面端。沿用 ListNativeDatabaseResources、DescribeNativeDatabaseResource、ExecuteNativeDatabaseQuery 和 MutateNativeDatabaseResource，无需新增 Wails 绑定。在 NativeDatabasePanel 中按需导入消息和搜索工作区，使用 ResourceBrowser 管理过滤、选择和宽度。JsonEditor 使用 CodeMirror 进行 JSON 着色和诊断。宽度低于 660 像素时，侧栏改为可搜索的下拉选择。

## 消息调试

1. 进入 Kafka、RabbitMQ 或 RocketMQ 连接。选择 Topic 或队列，必要时选择分区或 Broker。RabbitMQ 无法从 Management API 列出队列时，可以手动指定队列名。
2. 本地模拟仅在已打开的工作区内运行。选择「发送消息」，输入文本或 JSON，也可填入示例。点「模拟发送」，切换到「消费消息」再点「模拟消费」。本地队列按会话和目标隔离，所有目标合计最多缓存 100 条。切换模式会清空发送草稿，关闭会话会清空待消费数据。连接和资源元数据仍来自服务端。
3. 切到「真实集群」后，选择目标并确认发送。消息操作的 parent 为 messages，写入操作名为 send_message。发送单条文本或 JSON 的消息体上限为 256 KiB。单次拉取 1 至 50 条，消息体预览最多 64 KiB，非 UTF-8 内容显示 Base64。
4. Kafka 使用 [franz-go](https://pkg.go.dev/github.com/twmb/franz-go/pkg/kgo) 指定单个分区，按最早、尾部回退或显式位点取一批，最长等待 5 秒。Key 和 Headers 可选。位点使用十进制字符串，避免大整数精度损失。
5. RocketMQ 基于 [PullFrom](https://pkg.go.dev/github.com/apache/rocketmq-client-go/v2#PullConsumer) 和同步生产者。按已有写队列路由选择 Broker 和队列，支持 Key 和 Tag。调试组按连接独立生成，关闭自动提交，按指定队列读取。最近消息通过首个响应的可用范围定位。
6. RabbitMQ 从默认交换机按队列名路由，支持 Message ID 和 Headers。投递时校验 mandatory 退回与发布确认。取样使用独立通道的手动确认模式，在整批取完或出现错误后请求批量重新入队。请先核对[队列重投行为](https://www.rabbitmq.com/docs/nack)，取样可能改变投递顺序，不适合依赖严格顺序的生产消费。

## Elasticsearch 模板与检索

- 在「模板管理」切换索引、组件和旧版模板。查询的 parent 分别是 index_template、component_template、template。名称为空时按 filter_path 读取列表摘要，选中后重新获取完整定义。响应超限报错，不以截断结果填充编辑器。
- 更新前比较刚读到的定义与编辑基线。新建或复制使用 create_template 并附加 create=true，更新使用 update_template。两者均校验目标名称、正文及 acknowledged。草稿保留在当前会话，切换模板或刷新模板前确认是否丢弃。跨功能页签保留草稿，关闭连接后清空。
- 索引模板的「模拟模板」使用 [POST /_index_template/_simulate](https://www.elastic.co/docs/api/elasticsearch/v8/operation/operation-indices-simulate-template)，仅预览服务端合并结果。旧版和组件类型分别对应 [旧版模板接口](https://www.elastic.co/docs/api/elasticsearch/v8/operation/operation-indices-get-template) 和 [组件模板接口](https://www.elastic.co/docs/api/elasticsearch/operation/operation-cluster-put-component-template)。
- Discover 的起点和条数由工具栏控制。可选择时间字段和相对范围，翻页沿用上次实际提交的查询。索引管理提供字段筛选与完整 Mapping。Dev Tools 保留受限请求范围，可回填本次会话最近 15 个请求，支持 Ctrl / Cmd + Enter 运行。
- 查询、结果、文档和提案回填使用 lossless-json 保留长整数和高精度小数。模板编辑器对原始 JSON 文本进行格式化，保存时提交编辑器中的完整内容。无文档 ID 的写入走 POST，有 ID 的覆盖写入走 PUT。

## 其他数据库

关系表使用原始行和列位置跟踪编辑，视图排序和过滤会清空行选择。存在待保存修改时阻止新查询或切页。主键缺列时禁止生成不完整的更新和删除条件。

Redis 固定一次扫描的 MATCH，合并游标页时按原始键名去重，空页仍保留继续加载入口。切库或重新选择键会使旧请求响应失效。删除当前键成功后清空编辑器，无需再读已删除的键。

## 验证环境

用 kfake 启动临时 Kafka 服务，用 httptest 校验 ES 请求和响应。RabbitMQ 通道和 RocketMQ 拉取器使用测试替身。浏览器使用临时 Vite 服务、模拟 Wails 绑定和无头 Chrome，覆盖亮暗主题、窄窗口、模拟与真实模式切换、取消发送、模板编辑保存、表格排序和 Redis 切库。没有访问用户配置、业务队列或真实索引。
