# 长消息截断保留完整字符

## 背景

RabbitMQ 真实中文消息跨越 64 KiB 预览边界，原实现先截断再判断编码，导致有效文本误显示为 Base64。

## 范围

Kafka、RabbitMQ、RocketMQ 共用的预览先判断原始字节是否为 UTF-8，有效文本回退到完整字符边界。仍保留原始字节数、截断标记和二进制预览。

## 修改文件

`internal/service/native_messages.go`、`internal/service/native_messages_test.go`、`internal/service/live_middleware_integration_test.go`。

## 验证

单元测试覆盖二到四字节字符的各个截断位置与非法编码，RabbitMQ 和 Kafka 均通过 65,541 字节实际消息的发送和读取。

## 剩余风险

编码判定需扫描完整消息。RocketMQ 未单独连接真实服务。
