# 中间件回环集成测试

## 背景

浏览器模拟测试无法校验真实协议帧、驱动序列化及服务端实际写入结果。

## 范围

增加显式启用的 Docker Compose 测试，覆盖 Docker、Elasticsearch、Redis、Kafka 和 RabbitMQ。默认 Go 测试不启动外部实例。

## 修改文件

- `scripts/live-middleware.compose.yml` 和 `scripts/test-live-middleware.sh`
- `internal/docker/live_integration_test.go` 和 `internal/service/live_middleware_integration_test.go`
- [设计](../../designs/2026-12-27-live-middleware.md)和[回归报告](../../development/2026-12-27-live-middleware.md)

## 验证

新建环境执行 `./scripts/test-live-middleware.sh`，10 项通过，退出后检查项目容器、卷和网络均已删除。常规 Go 测试 471 项及竞态和静态检查通过。

## 剩余风险

需要指定的回环端口空闲且本机 Docker 可用。强制终止脚本可能阻止自动清理。单机实例无法覆盖生产集群拓扑。
