# 关系表与 Redis 切换视图后的操作目标修复

## 背景

关系表排序和过滤会改变行号，若按可见位置绑定修改，可能把编辑结果写到另一条记录。部分复合主键也可能产生不完整的变更条件。Redis 扫描空页后可能仍有数据，切库和删除时还可能出现旧键详情或误删首尾带空格的键。

## 范围

- 表格用原始行定位草稿，排序和过滤后清空选择。主键列缺失时禁止生成更新和删除语句。未保存修改会阻止切页和重新查询。
- 更换每页条数时使用新值，下一页入口依据查询返回行数判断。组件卸载时清理监听。
- Redis 扫描固定本轮筛选条件，按完整键名去重，空页仍可继续加载。批量删除保留键名空格。切库、切换键和删除后不再让旧响应填回详情。

## 修改文件

- `frontend/src/components/DatabaseTablePanel.svelte`、`RedisKeyEditor.svelte`、`workspaces/RedisWorkspace.svelte`。
- `frontend/src/lib/tableDataMutations.js`、`nativeDatabaseOperations.js`，对应 `frontend/test/tableDataMutations.test.js`、`elasticsearchTemplates.test.js` 中的回归用例。
- `internal/service/native_redis_operations.go` 和 `internal/service/native_database_operations_test.go`。
- 随生产构建更新 `frontend/build/assets/index.js` 和 `index.css`。详见[实现记录](../../development/2026-12-12-database-workspaces.md)。

## 验证

- Go 服务测试、全量测试和静态检查通过，前端 376 项测试通过。覆盖复合主键缺列和 Redis 键名首尾空格。
- 浏览器使用模拟数据，编辑第 1 条记录后倒序排列，首行变成第 100 条，保存语句仍定位主键 1。切换每页 25 条后请求包含 LIMIT 25。验证 Redis 首次扫描空页后继续加载，切换逻辑库后读取新库的键。
- 前端生产构建和 Wails macOS arm64 编译通过。

## 剩余风险

未在真实数据库执行写入。排序和筛选仍针对当前页。Redis 扫描期间若有并发写入，各页内容可能变化，客户端去重不能提供事务快照。
