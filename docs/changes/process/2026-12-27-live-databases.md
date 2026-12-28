# 增加四库原生实例回归

## 背景

此前在 PostgreSQL 上加载不同 JDBC 驱动，无法覆盖金仓和 openGauss 原生语法及元数据行为。MongoDB 文档冲突还需要真实 BSON 比较语义。

## 范围

独立测试脚本显式启动隔离实例。测试仅使用专用端口和随机凭据，未配置时常规测试不连接真实数据库。

## 修改文件

- `scripts/test-live-databases.sh`
- `internal/service/live_databases_integration_test.go`
- [设计记录](../../designs/2026-12-27-live-databases.md)与[开发及复测报告](../../development/2026-12-27-live-databases.md)

## 验证

空环境运行脚本，四个服务端均通过。Go 474 项、竞态检测、静态检查和 JDBC 回归通过。本轮生成 macOS arm64 本地包。

## 剩余风险

当前自动部署仅适用于本地 ARM64 Docker。强制中止时可能需要按测试标签核对残余容器。
