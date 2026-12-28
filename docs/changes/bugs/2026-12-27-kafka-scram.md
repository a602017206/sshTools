# 修复 Kafka 密码模式未向客户端传递认证信息

## 背景

添加连接时可以填写 Kafka 账号和密码，原客户端只使用服务地址，无法通过启用认证的监听端口读取主题。

## 范围

密码模式明确显示 SASL/SCRAM-SHA-256。通过 franz-go 设置认证机制，用户名或密码缺失时拒绝用不完整的配置建立客户端。保留无认证模式。独立读取客户端沿用主客户端选项。

## 修改文件

- `frontend/src/components/AddAssetDialog.svelte`
- `frontend/src/lib/nativeDatabaseTypes.js`
- `frontend/test/nativeDatabaseTypes.test.js`
- `internal/service/native_kafka.go`
- `internal/service/native_kafka_test.go`
- `internal/service/live_middleware_integration_test.go`
- `scripts/live-middleware.compose.yml`
- `scripts/test-live-middleware.sh`
- `scripts/desktop-middleware/scenarios.js`
- `scripts/desktop-middleware/verify.sh`
- `scripts/desktop-qa/runner.go.in`

## 验证

单测检查凭据缺失的错误分支。通过同一 Kafka 3.9.1 实例的无认证与 SCRAM 监听端口测试。`TestLiveKafkaSCRAM` 读取主题分区，原生桌面回归检查测试连接、重新打开时输入密码、拒绝保存后继续查看详情。另用保存的密码向分区 1 实际发送一条消息，使用独立客户端读回正文和消息头，核对服务端位点通过。

## 剩余风险

本次仅覆盖 SASL_PLAINTEXT 下的 SCRAM-SHA-256，未提供 TLS、PLAIN 或 SCRAM-SHA-512。旧连接若填过无效的账号密码且实际使用免认证端口，需要改为“无”。
