# 表设计草稿和约束变更校验

## 背景

原字段修改逻辑可能把清空字段名解释为移除字段。MySQL 重写列可能丢失自增等特殊属性，PostgreSQL 主键名也可能与常见默认命名不同。

## 范围

- 未命名字段、重名、精度错误和主键直接移除均阻止保存。初始化新表时同步计算默认字段、主键数和预览。按名称对齐原字段，避免移除一行后其余行全部被标为修改。
- MySQL 保留普通字段注释和文本默认值。对无法从网格完整还原的特殊列限制整列改写，单独改名使用 RENAME COLUMN。读取 PostgreSQL 兼容库实际主键约束名，读取失败时禁用原主键替换。MySQL 和 PostgreSQL 兼容方言替换主键时合并为一条 ALTER TABLE。

## 修改文件

`frontend/src/components/TableStructurePanel.svelte`、`frontend/src/lib/tableDesign.js`、`frontend/src/lib/tableAlterSQL.js`、`frontend/src/lib/tableDefinitionSQL.js`、`frontend/test/tableDesignIndexes.test.js` 和前端构建产物。

## 验证

前端全量测试通过。使用模拟绑定在 Chrome 中验证清空、重名、改名、自增和取消操作。新建 SQLite 表在暗色窄屏下显示三个默认字段且主键数正确。临时数据库集成测试覆盖实际新增字段、改名与删除。

## 剩余风险

特殊列识别依赖服务器返回的 DDL，不能覆盖所有厂商扩展。旧版 MySQL 可能不支持 RENAME COLUMN。DDL 执行前仍需检查预览，并注意类型收窄和已有数据约束。
