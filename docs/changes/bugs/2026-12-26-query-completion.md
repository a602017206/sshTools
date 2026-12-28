# 修复长脚本的字段补全漏项

## 背景

大脚本首次解析可能仅覆盖首屏，直接读取未完成的语法树会遗漏光标后方的表别名，也可能误判注释范围。

## 范围

补全时先请求解析至光标后最多 4096 个字符，限制本次同步解析时间。别名和词法检查复用同一棵语法树，尚未覆盖光标时不提供推测结果。

## 修改文件

- `frontend/src/lib/queryEditor.js`、`frontend/test/queryEditor.test.js` 和 `frontend/build/assets/QuerySqlEditor.js`。

参见[工作台设计](../../designs/2026-12-26-operations-workbench.md)和[实现与验证记录](../../development/2026-12-26-operations-workbench.md)。

## 验证

增加 380 条前置语句后再补全别名的用例。修复前稳定失败，修复后该文件 9 项、前端全量 489 项均通过。

## 剩余风险

特别长的单条语句若在时间预算内无法解析到引用位置，仍可能需要等待后台解析后再次触发补全。
