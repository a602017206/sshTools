# MySQL 查询会话实现

## 调用路径

`DatabaseTablePanel` 的新建查询与表格 SQL 编辑器通过 `usesEditorQuerySession` 判断是否需要独立连接。MySQL 有库名时，第一次执行调用已有的 `OpenDatabaseQuerySession`，缓存返回的会话 ID，组件销毁时释放。表格默认浏览和元数据加载仍使用原连接。

`DatabaseService.OpenQuerySession` 复制主连接配置，用 `QueryDatabase` 记录该页选择的库。JDBC 网关在连接完成后通过 `SQLFilePreamble` 生成带反引号转义的 `USE`，再校验 `SELECT DATABASE()` 只有一行一列且与目标一致。失败时关闭新连接，不向编辑器返回可用会话。初始化语句不计入用户的执行结果。

## 异常与恢复

未指定数据库时允许执行服务器级语句。驱动报告 `No database selected` 时按查询错误给出中文选库提示。独立 MySQL 查询连接重建时重新选择并核对初始数据库，向用户报告会话变量与事务状态丢失，中断批次。用户应先核对之前的写入结果，再初始化后续语句所需的变量。

## 复核方法

模拟主连接无默认库，从两个库进入不同查询页，检查每页只建立一个查询会话。在同一页按顺序提交变量赋值、未限定表名的查询和使用变量的语句。模拟选库失败时检查连接释放、后续语句停止以及原连接保留。
