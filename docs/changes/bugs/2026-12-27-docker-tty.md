# Docker TTY 容器日志读取

## 背景

TTY 原始日志按复用帧解析会丢失首段，导致历史记录为空、意外结束或跟随请求超时。

## 范围

历史和跟随请求根据 Docker 响应类型共用同一个读取入口。原始字节流直接读取，普通容器继续解帧。

## 修改文件

`internal/docker/container_logs.go`、`internal/docker/container_ops_test.go`、`internal/docker/live_integration_test.go`。

## 验证

单元测试覆盖短行、中文和 CRLF。Docker Engine 29.9.2 上 TTY 和普通容器的历史与实时日志均已通过，取消跟随测试通过。

## 剩余风险

依赖引擎和代理正确标识日志响应类型。本轮未测试旧版 Docker 或改写响应头的反向代理。
