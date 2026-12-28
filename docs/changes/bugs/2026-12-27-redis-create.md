# Redis 新建键保护和空集合反馈

## 背景

真实 Redis 实例上同名新建会改写原数据，跨类型创建还会丢失原类型。空集合未写入时也会提示成功。

## 范围

将创建意图传给 Redis 客户端。新建字符串使用 SET NX，新建集合使用 WATCH、存在性检查与事务。拒绝没有有效项的集合，保留已有键的正常编辑入口。

## 修改文件

`internal/service/native_redis.go`、`internal/service/native_redis_operations.go`、`internal/service/native_redis_test.go`、`internal/service/live_middleware_integration_test.go`。

## 验证

Redis 7.4.12 回归覆盖同名及跨类型创建、原值与 TTL、8 个并发请求、四种空集合和正常单项操作。真实回归和常规测试通过。

## 剩余风险

集合新建需要相应 Redis 事务权限。冲突时提示失败，调用方需重新选择键名。
