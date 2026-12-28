# 运维工作台实现与验证

[设计记录](../designs/2026-12-26-operations-workbench.md)说明各工作区的责任边界。以下按操作入口列出数据流和回归方法。

## SSH 会话

启动页复用资产和认证流程。工具栏可以再开一个会话，选择另一条在线会话并排对照，切换横向或纵向分栏，清屏或回到底部。两条会话复用已有终端实例，点击改变当前目标。比例按 `sshSplit` 保存，可在 20% 至 80% 之间调整，双击恢复均分。

打开「命令提示」可搜索 Linux、macOS、PowerShell 共 36 条模板。可用「端口」「信号」「硬件型号」「显卡」等词检索。端口与进程号先检查范围，再生成单行文本。收藏仅在本机记录模板标识。填入会发送给打开面板时选定的普通终端，不带回车。执行前应检查光标所在行和已有输入。切换目标会关闭提示。隐藏入口位于「全局设置 → 会话与建议 → 终端命令」，与历史补全独立。

## SQL 查询

两个编辑器均可从「查询库」查看方言模板、本页历史、当前连接的收藏。选中部分 SQL 可单独收藏。预览、复制与新标签打开互相独立，不会自动运行。收藏按资产、产品、库、模式隔离，使用本机明文存储，不能保存密钥或敏感数据。历史仅在当前页保留。

Percona Server 使用 MySQL 驱动。TimescaleDB、Greenplum 使用 PostgreSQL 驱动，从数据库节点新建查询且未指定模式时使用 `public`。Greenplum 的表格按分析型产品处理，不开放行编辑和导入。编辑器中的显式 SQL 由服务器权限决定。MariaDB、TiDB、OceanBase 的 MySQL 模式复用已选库的独立查询会话。选库及会话生命周期见 [MySQL 查询会话](2026-12-24-mysql-query-database.md)。

## 缓存、搜索和消息

- Valkey、KeyDB 通过 Redis 协议打开键空间。Memcached 使用独立工作区。统计信息来自 `stats`，键按完整名称发起 `gets`。新增用 `add`，更新向服务器提交原 flags 和 CAS 版本。令牌使用字符串保留精度。脏草稿在切换键时保留，确认丢弃并成功读取后才替换。删除只按名称执行，确认时提示并发变化风险。
- OpenSearch 通过固定目标的 REST 客户端访问。主机可填写 `https://` 前缀，端口单独填写。Elasticsearch 和 OpenSearch 的别名与线程池视图只发起 GET。RabbitMQ 使用当前虚拟主机的队列管理接口，监控页不发起消费。三种快照支持搜索、列排序、聚焦异常或写入别名、每页 40 项和复制本页 JSON。
- 容器详情按完整 ID 请求。诊断复制只包含身份、状态和选定的诊断指标。环境值默认遮盖，仅按名称筛选。隧道「使用指南」区分本地、远程与动态转发。示例依照监听端口和目标服务生成，只允许复制，不携带认证秘密。

## 回归及本地构建

- 运行 `go test -v ./internal/service`、`go test ./...`、`go test -race ./...`、`go vet ./...`。协议测试通过回环 HTTP 和 TCP 服务校验认证、请求路径、队列缺失指标、缓存读写及过期版本冲突。
- 在 `frontend` 运行 `node --test test/*.test.js`，489 项通过。另行运行 `node --test test/terminalClipboardContract.test.js test/terminalSelection.test.js test/terminalShortcuts.test.js`，23 项通过。
- Chrome 加载生产资源，以模拟 Wails 接口分别验证 MySQL 会话、查询库、SSH、缓存与搜索及消息、容器、隧道。覆盖选区与当前语句、跨库隔离、选库失败中断、分屏输入目标、缓存草稿、只读监控、容器替换及快速切换、隧道修复和窄窗。未使用真实用户连接。
- 在隔离目录通过 Wails 和 JDK 21 构建 `v0.0.28-local.20261226.2116`，更新前端生成资源与绑定模型。macOS arm64 临时签名通过严格校验。ZIP 解包后的可执行文件与构建结果逐字节一致。DMG 完整性和两份 SHA-256 均已校验。产物在 `build/bin/`，没有修改发布标签。

## 修改追踪

- [SSH 启动、分屏与命令](../changes/features/2026-12-26-ssh-workbench.md)
- [查询库和 JDBC 产品](../changes/features/2026-12-26-query-library.md)
- [中间件工作区](../changes/features/2026-12-26-middleware-workspaces.md)
- [容器诊断与隧道使用指南](../changes/features/2026-12-26-container-tunnel.md)
- [长脚本中的字段补全](../changes/bugs/2026-12-26-query-completion.md)
