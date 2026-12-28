# 修复长脚本下字段自动补全偶发缺失

## 背景

全量前端测试中首次发现长脚本末尾的表别名可能无法补全字段。单独重复执行也能复现。首次解析超时后，编辑器读取的语法树可能尚未覆盖光标或其后的 FROM。

## 范围

分次请求 CodeMirror 解析，单次预算 8 毫秒，最多 12 次，间隙让出事件循环并检查取消状态。语法树未覆盖光标时停止推断，保留原有的注释、字符串和当前语句边界处理。

## 修改文件

- `frontend/src/lib/queryEditor.js`、`frontend/test/queryEditor.test.js`
- `scripts/desktop-db/scenarios.js`

## 验证

新增长文档与取消用例。修复后 `node --test test/queryEditor.test.js` 连续六轮通过，前端全套测试通过。PostgreSQL、金仓、openGauss 在原生 WebView 中输入 450 条前置语句，在最后一条 SQL 的 `w.ti` 位置触发补全，均出现 title 候选。

## 剩余风险

超长脚本仍受解析预算和光标后 4096 个字符的范围限制，补全不保证覆盖任意复杂度的 SQL。
