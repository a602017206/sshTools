# 数据库连接与记录编辑实现说明

## 使用入口

在桌面端的数据库分组中新建连接，点击“浏览类型”后可按名称、驱动、端口查找。选型后会设置默认端口并关联驱动版本。首次连接前到全局设置的 JDBC 驱动管理中搜索产品名，安装对应驱动。数据库服务仍由用户自行提供。

| 连接类型 | 使用的 JDBC 驱动 | 默认端口 | 说明 |
| --- | --- | --- | --- |
| MariaDB | MariaDB 3.5.6 | 3306 | 使用 MySQL 方言 |
| DuckDB | DuckDB 1.4.4.0 | 无 | 文件或 `:memory:`，默认 Schema 为 main |
| ClickHouse | ClickHouse 0.9.4 全量包 | 8123 | HTTP 接口，默认库 default |
| TiDB | MySQL | 4000 | MySQL 协议 |
| OceanBase | MySQL | 2881 | 仅 MySQL 模式，按部署填写端口和租户用户名 |
| Apache Doris | MySQL | 9030 | 查询端口 |
| StarRocks | MySQL | 9030 | 查询端口 |
| CockroachDB | PostgreSQL | 26257 | 当前连接库，默认 defaultdb |
| YugabyteDB | PostgreSQL | 5433 | YSQL 接口，默认 yugabyte |

新增的网络连接可显式勾选“使用空密码连接”，用户名保留。文件数据库可选择已有文件或输入路径，测试连接也可能创建文件。`:memory:` 的内容仅在该连接存活期间有效。断开、进程重启或重连会丢失内存数据。

## 导航与记录

- 侧栏只请求展开的节点。搜索范围为库名、已加载的 Schema 和对象，刷新会清空缓存与展开状态。双击表名或按回车打开数据，“结构”打开表结构。双击视图生成可检查的查询语句。
- 表格与表单共享当前页的查询结果和草稿。表单的上一条、下一条按当前筛选和排序后的顺序移动。页内查找针对原始值。双击单元格、按 F2 或点“展开”打开多行编辑器。格式化 JSON 保留大整数，未通过解析时保留原文。
- “应用到草稿”只改变本地状态，使用工具栏的“保存”执行更新。单元格草稿使用原行下标与列下标定位。遇到复合主键字段不完整时拒绝生成更新。无主键时按原始整行匹配，同值重复行可能同时受影响。多行更新逐条提交，遇到中途失败时应先核实已写入的记录。
- ClickHouse、Doris 和 StarRocks 的网格、表单与结构面板只读。自定义 SQL 结果也按只读展示。SQL 编辑器仍按账号权限执行输入的语句。复制表、改表等操作取决于具体服务版本和 SQL 支持范围。

## 实现与验证

驱动清单升至第 6 版，按原有合并逻辑保留自定义驱动。产品标识用于展示、默认端口和功能判断。Go 的 `JDBCDriverID` 与前端的 `jdbcDriverId` 决定共享驱动。驱动管理和连接测试均按实际选定的版本处理。Agent 引入 SLF4J 运行时，行消息新增从零开始的空值列下标 `null_indices`。旧 Agent 不返回该信息，需要与新版客户端一起更新。

前端验证使用 `cd frontend && node --test test/*.test.js src/lib/*.test.js` 和 `npm run build`。后端验证使用 `go test ./internal/service -v`、`go test ./...`、`go vet ./...` 及 `./scripts/test-jdbc-agent.sh`。

本地文件集成测试需先构建 Agent，并准备清单所列的 SQLite 和 DuckDB 两个原名驱动文件。在项目根目录使用 JDK 21，指定包含驱动文件的目录。测试使用临时回环服务和临时库，复用安装器校验摘要。

```sh
JDBC_TEST_DRIVERS=/path/to/jars \
JDBC_AGENT_JAR="$PWD/jdbc-agent/build/libs/sshtools-jdbc-agent-all.jar" \
go test -count=1 -tags=integration ./internal/service -run '^TestJDBCFileProfiles$' -v
```

桌面验证使用已构建的前端和本地 Wails 绑定，执行 `wails build -s -skipbindings -m -nosyncgomod -nopackage -nocolour -o AHaSSHTools-DBCheck`，输出为单独的 macOS 验证二进制。
