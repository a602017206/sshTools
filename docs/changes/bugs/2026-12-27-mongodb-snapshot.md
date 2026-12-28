# 修复 MongoDB 等值异型修改被旧快照覆盖

## 背景

真实 MongoDB 的数值比较可能把不同 BSON 数字类型视为相等。将 int 改为数值相同的 long 后，旧快照仍能替换或删除该文档。

## 范围

在原有整文档比较条件中添加数字类型校验，覆盖嵌套对象和数组。先检查值与结构，再比较类型。检查和写入在同一个服务端操作完成。

## 修改文件

`internal/service/native_mongodb_documents.go`、`internal/service/native_mongodb_documents_test.go`、`internal/service/live_databases_integration_test.go`。

## 验证

在 MongoDB 7.0.50 复现错误覆盖和删除，修复后旧快照均被拒绝，最新快照可正常操作。验证了数组内带点号字段的 long 与 double 变更以及大整数、日期和 Decimal128 读回。

## 剩余风险

大量数值字段会增加条件表达式长度。含特殊字段和数组内对象的检查使用 $getField，未验证旧版服务端兼容性。
