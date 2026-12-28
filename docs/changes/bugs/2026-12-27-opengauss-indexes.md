# 恢复 openGauss 表设计中的索引管理

## 背景

openGauss Lite 6.0.0 不接受原索引查询中的 `LATERAL generate_series`。设计页因此无法加载索引并禁用新建操作。原查询也没有正确还原降序列。

## 范围

openGauss 根据 `max_index_keys` 生成列序号并限定在索引的实际列数内。PostgreSQL 和金仓保留现有列枚举方式。通过 `indoption` 的零基下标读取排序方向。

## 修改文件

- `frontend/src/lib/tableIndexes.js`
- `frontend/test/tableDesignIndexes.test.js`
- `scripts/desktop-db/scenarios.js`

## 验证

用真实 openGauss 和 gsql 复现语法错误。修复后在三个关系库中通过桌面设计表界面核对主键保护、创建复合索引、重新读取列顺序和 DESC 标记、删除索引。前端相关单测通过。

## 剩余风险

本轮使用 openGauss Lite 单机版。标准版、分布式集群、表达式索引和不同权限组合仍需另验。
