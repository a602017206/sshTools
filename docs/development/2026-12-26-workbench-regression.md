# 工作台回归报告与复测方法

本轮从 2026 年 12 月 26 日运行至 27 日，使用隔离的测试连接、回环服务和浏览器存储。未使用已保存资产、真实业务表或线上队列。参见[回归设计](../designs/2026-12-26-workbench-regression.md)。

## 测试结论

| 层次 | 实际验证 | 结果 |
| --- | --- | --- |
| Go 主模块 | 配置、接口、Docker、服务层、SSH、隧道等，含服务层 260 项 | 469 个顶层用例通过，竞态检测、含集成测试的静态检查通过 |
| 移动端 Go | 独立模块测试及静态检查 | 2 项通过 |
| 前端 | Node 测试，含 SQL、Redis 数据结构、消息调试、布局持久化与主题 | 490 项通过，其中终端剪贴板等 23 项单独复跑通过 |
| 浏览器 | 实际编译的 Svelte 页面，模拟 Wails 调用，隔离外部请求 | 11 项通过 |
| JDBC | JDK 21、Gradle、代理启动与崩溃恢复、H2 内存/文件/TCP、SQLite、DuckDB 和跨库同步 | 10 项 Java 测试及 4 个 Go 集成用例通过 |
| 回环服务 | MySQL 8.4、Memcached、Valkey，使用应用的连接及读写实现 | 2 个 Go 集成用例通过，缓存用例包含两个子项 |
| Flutter | 3.38.5，390 与 800 两种宽度，依次打开五个页面并返回会话列表 | 2 项通过，静态分析无问题 |
| 构建 | 发布工作流检查、Wails macOS arm64 生产构建、临时签名和分发文件校验 | 通过，未发布 |

统计按各套件拆分，重复执行、子测试与竞态检测不另计。浏览器通过只代表前端在给定接口响应下行为正确。

## 关键复现

- MySQL 从未选库的主连接打开指定库查询会话，创建临时表并执行 `SET`、`SELECT ... INTO` 和递归插入，校验库名、行数 100 和关联编号 7。另一个查询会话没有前一页的变量，主连接仍未选库。未执行截图中的业务写入。
- Memcached 和 Valkey 使用随机键、60 秒过期时间和结束清理，验证中文、换行及读取。Memcached 还验证旧 CAS 令牌不会覆盖新值。
- 回环 SSH 只提供回显及内存 SFTP。验证握手、终端回显、调整大小、上传下载、空文件、中文路径、重命名、列表及删除。注入提前结束、短写和关闭错误，修复前可误报成功，修复后返回错误。
- 浏览器逐项覆盖 SSH 分屏和命令填入、MySQL 查询与收藏、容器详情和日志、Redis CLI、Elasticsearch Dev Tools、Kafka、RocketMQ、Memcached 及兼容键空间、OpenSearch 与 RabbitMQ、隧道指南、清空命令参数。重点断言跨分区草稿隔离、取消无写入、旧响应不覆盖新选择和后台停止轮询。

## 复测入口

在仓库根目录运行以下命令。前端需已安装锁文件依赖并能启动 Chrome，也可设置 `CHROME_PATH` 指定可执行文件。

```sh
go test -count=1 -v ./...
go test -count=1 -race ./...
go vet -tags=integration ./...
(cd mobile && go test -count=1 ./... && go vet ./...)
(cd frontend && npm test && npm run test:e2e)
./scripts/test-jdbc-agent.sh
bash scripts/test-release-workflow.sh
```

扩展集成测试只连接本机。使用独立空实例并在环境中设置相应变量，不要写入仓库。

- MySQL 需要数据库及用户 `workbench_qa`、建临时表权限、`QA_MYSQL_PORT`、`QA_MYSQL_PASSWORD`、指向 JDBC 驱动目录的绝对路径 `QA_MYSQL_JARS` 及已构建的 `JDBC_AGENT_JAR`。在 PATH 中提供 Java。
- 缓存需要 `QA_MEMCACHED_PORT` 和 `QA_VALKEY_PORT`。运行 `go test -count=1 -v -tags=integration ./internal/service -run '^TestWorkbench'`，检查各项确实执行。端口未配置时相应测试跳过。
- 驱动场景使用 `JDBC_AGENT_JAR`、`JDBC_TEST_DRIVERS` 和 `H2_JARS`。本次还在回环端口 19092 启动临时 H2 服务，设置 `H2_TEST_TCP=1` 后运行 `go test -count=1 -v -tags=integration ./internal/service -run 'TestJDBCFileProfiles|TestH2BuiltinProfile'`。
- Flutter 在临时工程副本解析依赖，运行 `flutter test --no-pub` 和 `flutter analyze --no-pub`，未更新仓库锁文件。

## 本地包与边界

版本 `v0.0.28-local.20261227.0024`。在隔离源码副本构建，检查 arm64 架构和版本，执行 ad-hoc 签名并验证。对 ZIP 执行解压、签名复核和可执行文件逐字节比对，对 DMG 执行磁盘映像校验。两份文件及同名 SHA-256 校验文件位于 `build/bin/`。未做 Apple 公证，未推送标签。

未在业务服务器上连接 Docker、外部 SSH、隧道、消息或搜索集群。Redis CLI 浏览器用例使用模拟接口，缓存实测使用 Valkey 与 Memcached。未在真实 PostgreSQL、金仓、openGauss、MongoDB 等其余数据库逐个联调。未验证原生桌面 WebView 的全部操作、移动真机、Windows、Linux 或 macOS Intel 包。
