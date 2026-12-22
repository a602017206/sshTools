# 两个 SQL 编辑器支持运行光标所在语句

## 背景

编辑多条 SQL 时，原有运行命令需要手动选中目标，否则会执行全文。

## 范围

独立查询和表页的 SQL 工具栏新增「运行当前语句」，快捷键为 Ctrl / ⌘ + Shift + Enter。已有选区时以光标活动端为准。语句之间的独立空行只提示，不发请求。原有运行、选区及批量结果展示方式保持不变。

## 修改文件

- `frontend/src/components/QuerySqlEditor.svelte`、`frontend/src/components/DatabaseTablePanel.svelte`
- `frontend/src/lib/sqlBatch.js`
- `frontend/test/sqlBatch.test.js`、`frontend/test/databaseTableWorkspace.test.js`
- `frontend/build/assets/QuerySqlEditor.js`、`frontend/build/assets/index.js`
- `docs/designs/2026-12-22-sql-current-statement.md`、`docs/development/2026-12-22-sql-current-statement.md` 和本文

## 验证

- 在 `frontend` 下运行 `node --test test/*.test.js`，412 项全部通过。
- Vite 生产构建成功，隔离目录中的构建资源与同步后的项目资源一致。
- Chrome 和临时 SQLite 内存库验证两个编辑器的按钮、两种快捷键、反向选区、首字符、空行、分号行尾、后续未完成草稿和普通批量执行。回归检查覆盖补全、格式化、分页、结果切换和未保存修改保护。

## 剩余风险

光标定位沿用批量执行的分号边界规则。未支持 MySQL 自定义分隔符等客户端指令。其他数据库方言依靠单元测试覆盖，未在原生桌面窗口或真实远程数据库中验证。
