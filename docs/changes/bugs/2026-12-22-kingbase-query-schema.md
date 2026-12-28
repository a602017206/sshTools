# 修复 PostgreSQL、openGauss 和金仓 SQL 编辑器未使用选中模式的问题

## 背景

选择 postgres 库的 kbms 模式后执行未带模式前缀的 ALTER TABLE，主连接可能找不到目标表，或命中默认模式下的同名表。错误还可能被误报为连接失败。

## 范围

PostgreSQL、openGauss 和金仓新建查询和表页 SQL 在选定 Schema 后按标签页建立独立查询会话，连接与恢复时设置并核对库和模式。初始化失败不提交业务 SQL。未指定模式时保持原行为。将关系不存在的英文报错标为 SQL 执行失败。修复内置 openGauss 6.0.0 的连接前提，使驱动类和地址与实际 JAR 一致。

## 修改文件

- `app.go`、`internal/config/database.go`
- `internal/service/database_service.go`、`internal/service/jdbc_gateway.go`、`internal/service/jdbc_errors.go`、`internal/service/database_query_session_test.go`
- `internal/service/jdbc_builtin_manifest.json`、`internal/service/jdbc_catalog_test.go`
- `frontend/src/lib/jdbcProducts.js`、`frontend/test/jdbcProducts.test.js`
- `frontend/src/components/DatabaseTablePanel.svelte`、`frontend/wailsjs/go/main/App.js`、`frontend/wailsjs/go/main/App.d.ts`、`frontend/build/assets/index.js`
- `docs/designs/2026-12-22-kingbase-query-schema.md`、`docs/development/2026-12-22-kingbase-query-schema.md` 和本文

## 验证

服务层详细测试、主模块全量 Go 测试及前端 417 项测试通过。覆盖三类会话的重连与模式校验、驱动清单升级及自定义配置保留。使用 PostgreSQL 42.7.7、openGauss 6.0.0 和金仓 9.0.1 驱动连接临时 PostgreSQL 测试库，复现旧错误，验证 4 条 ALTER、1 条 UPDATE、同名表隔离、无效模式拦截和回滚。Chrome 模拟绑定核对两种编辑器的连接创建、复用和释放。Wails 的 macOS arm64 生产模式构建完成，本地测试包通过临时签名验证、ZIP 完整性和 SHA-256 检查。

## 剩余风险

openGauss 驱动测试使用临时兼容协议和目录视图。未在原生 openGauss、KingbaseES 服务端及用户权限环境验证。三种产品中每个指定模式并已执行过 SQL 的编辑器会额外占用一个连接，关闭标签页后释放。会话内显式修改搜索路径会影响本页后续执行。
