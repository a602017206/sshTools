# 表格操作、导入和数据同步支持字段搜索

## 背景

表字段较多时，使用原生下拉框逐项查找字段不便。

## 范围

筛选条件、排序规则和批量更新均可按字段名或已有字段说明搜索。允许键盘和鼠标选择，无匹配或取消时保留原字段。批量更新的字段框内回车只操作候选列表，切换字段时保留已输入的新值。按表格面板实际宽度调整窄屏规则行，使方向和移除按钮保持可见。

导入和数据同步的来源下拉框支持搜索列名和说明，可跳过单列。目标字段搜索保留隐藏行的映射，预览仍包含所有映射。同步优先使用来源表说明，文件列借用目标表中对应同名字段的说明。

## 修改文件

- `frontend/src/components/TableFieldSelect.svelte`、`frontend/src/components/DatabaseTablePanel.svelte`
- `frontend/src/lib/tableQueryBuilder.js`、`frontend/test/tableQueryBuilder.test.js`、`frontend/test/databaseTableWorkspace.test.js`
- `frontend/src/components/TableTransferDialog.svelte`、`frontend/src/lib/tableTransfer.js`、`frontend/test/tableTransfer.test.js`
- `frontend/build/assets/index.js`、`frontend/build/assets/index.css`
- `docs/designs/2026-12-22-table-field-search.md`、`docs/development/2026-12-22-table-field-search.md` 以及本文

## 验证

在 frontend 目录运行 `node --test test/*.test.js`，416 项全部通过。Vite 生产构建成功。使用 Chrome 和 SQLite 内存库验证字段搜索、取消和选中行为、实际提交的筛选排序语句及窄屏布局。批量修改测试还核对了字段框回车不提交表单，点击应用后仅更新选中的两行及指定字段。

文件导入与数据同步均通过浏览器检查，覆盖来源和目标的说明搜索、原始索引、跳过、二进制禁用、重新匹配、预览及向临时 SQLite 内存表提交选定字段。

## 剩余风险

字段说明取决于数据库驱动返回的元数据。未返回说明时仍可用字段名搜索。文件没有自带字段说明，无法唯一匹配同名目标列时仅按表头搜索。未在原生桌面窗口或真实跨库环境逐平台验证。
