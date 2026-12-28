# PostgreSQL、openGauss 和金仓查询会话实现与复现

## 原因与改动

`DatabaseTablePanel.svelte` 已拿到库名和 Schema，但手写 SQL 直接调用主会话的 `ExecuteDatabaseQuery`。对象列表可见的表不一定在此连接的默认搜索路径内。表数据浏览则通过限定表名查询，因此两种入口的表现可能不同。

新建查询和表页 SQL 通过 `usesSchemaQuerySession` 判断产品及所选模式。PostgreSQL、openGauss 和金仓通过 `OpenDatabaseQuerySession` 延迟创建独立会话。后端复制已有会话配置，保留驱动、属性和凭据，替换选中的数据库并保存查询模式。连接初始化复用 `SQLFilePreamble` 对模式名进行引用，设置搜索路径后执行 `SELECT current_database(), current_schema()` 核对实际结果。校验不通过时关闭新连接。托管网关重连经过相同初始化步骤。业务 SQL 仍走原来的逐条执行和结果显示逻辑。

## openGauss 驱动配置

项目下载的 `opengauss-jdbc-6.0.0.jar` 在 `META-INF/services/java.sql.Driver` 中声明 `org.postgresql.Driver`，旧配置会在打开连接时报告找不到类。清单版本由 6 升至 7，改用该类和 `jdbc:postgresql://{host}:{port}/{database}`。驱动仍从 openGauss 目录加载。清单合并时保留具有独立 ID 的用户配置。

## 验证方式

在本机临时 PostgreSQL 实例的 postgres 库创建 kbms 模式与测试表。使用项目 JDBC Agent，分别加载 PostgreSQL 42.7.7、openGauss 6.0.0 和金仓 9.0.1 驱动，先在主会话执行未限定表名的 ALTER，复现找不到表。随后创建 public 同名表，在独立模式连接执行四条新增列语句和一条补值 UPDATE，核对字段、默认值、主连接、另一个标签页和事务回滚。关闭后销毁临时实例，未访问业务数据库。

openGauss 驱动默认握手和系统目录与 PostgreSQL 有差异。仅在临时实例测试时为连接指定 `protocolVersion=3`，使用本地测试认证配置，并通过临时实例中的 `public.pg_database` 视图提供 `datcompatibility`。产品配置未加入这些测试参数或视图。未验证原生 openGauss 和 KingbaseES 服务端。

前端用 Chrome 加载实际表页组件和模拟绑定，核对独立查询、当前语句、表页 SQL、失败中止、关闭和异步创建期间关闭的调用记录。
