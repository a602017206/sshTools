# 表页复用新建查询编辑器与多结果标签

## 背景

表页的 SQL 模式使用普通文本框，缺少独立查询中的语法提示和选区执行功能。直接执行整个草稿会误发选区以外的语句。

## 范围

表页支持行号、语法高亮、选区或全文格式化、表名及字段补全、选区执行和逐条结果。表格和表单模式下通过“编辑 SQL”显示草稿。表刷新保留手写内容，选区及多结果只读。

## 修改文件

- frontend/src/components/DatabaseTablePanel.svelte、frontend/src/components/QuerySqlEditor.svelte、frontend/src/lib/queryEditor.js
- frontend/test/databaseTableWorkspace.test.js、frontend/test/queryEditor.test.js
- frontend/build/assets/QuerySqlEditor.js、frontend/build/assets/index.js、frontend/build/assets/index.css
- [设计记录](../../designs/2026-12-22-table-query-editor.md)与[开发记录](../../development/2026-12-22-table-query-editor.md)

## 验证

- 前端 node --test test/*.test.js 共 409 项通过，Vite 生产构建通过。仍有已有组件可访问性和资源体积警告。
- Chrome 通过模拟 Wails 绑定接入临时 SQLite 内存库，验证表页补全、选区格式化及撤销、快捷键、选区外语句未发送、批量结果切换、失败中止和空白选区。
- 验证不同结果的导出预览分别为 3 行 2 列和 1 行 1 列。核对未保存编辑保护、刷新后的可编辑状态、翻页、慢加载时保留草稿及独立查询回归。

## 剩余风险

未连接实际业务库或重新打包桌面应用。复杂嵌套查询的字段推导仍受现有补全器限制。批量执行遇错停止，不自动回滚先前写入。
