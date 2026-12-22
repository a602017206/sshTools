# 新建查询支持行号、高亮、SQL 格式化和元数据补全

## 背景

原生文本框难以定位长脚本中的行，也需要来回查看表结构才能输入字段。

## 范围

独立查询标签改用 CodeMirror 6，支持行号、方言高亮、选区或全文格式化、表名和字段补全。表页的 SQL 文本框保持原样。编辑器和格式化库按需加载。

## 修改文件

- frontend/src/components/DatabaseTablePanel.svelte、frontend/src/components/QuerySqlEditor.svelte、frontend/src/lib/queryEditor.js、frontend/test/queryEditor.test.js
- frontend/package.json、frontend/package-lock.json、frontend/package.json.md5
- frontend/build/assets 下的 QuerySqlEditor.js、QuerySqlEditor.css、index.css、index.js、index2.js 至 index6.js、_commonjsHelpers.js，以及因共享模块重新分包而变化的 RemoteTextEditorDialog.js、ElasticsearchWorkspace.js、KafkaWorkspace.js、workspace.js
- [设计记录](../../designs/2026-12-22-query-editor.md)和[实现记录](../../development/2026-12-22-query-editor.md)

## 验证

- 前端 node --test test/*.test.js 共 406 项通过。覆盖元数据范围、连接内复用、异常重试、别名和引号、DML、注释、选区边界与多语句格式化。
- Vite 生产构建通过，仍有现有组件可访问性及大包警告。Chrome 加载生产资源，使用模拟 PostgreSQL 元数据验证本地格式化和别名列补全。
- 通过临时 SQLite 内存库与模拟 Wails 绑定，验证行号、高亮、自动和手动补全、Tab 接受、选区格式化后执行、撤销、视图切换、DDL 后补全刷新、多结果与错误中止。

## 剩余风险

未连接真实业务库或重新打包桌面应用。候选受当前库、Schema 和元数据读取权限限制。复杂子查询、CTE 和跨 Schema 字段推导有限。数据库特有的过程语法可能无法格式化。
