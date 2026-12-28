# 补齐移动端嵌入模块的 Kafka 监控依赖

## 背景

Kafka 监控通过共享服务层引入 `kadm`。移动端有独立的 Go 模块，缺失该依赖的校验记录会导致发布流程在编译嵌入模块时失败。

## 范围

沿用根模块的 `github.com/twmb/franz-go/pkg/kadm v1.17.1`，仅同步间接依赖和校验记录。

## 修改文件

- `mobile/go.mod`
- `mobile/go.sum`

## 验证

在 `mobile/` 中执行 `go test -mod=readonly ./...` 复现缺失校验记录的问题。通过 `go test -mod=mod ./...` 补齐依赖后，执行 `go test -mod=readonly -count=1 ./...` 通过。模块文件仅增加一项间接依赖和两条校验记录。

## 剩余风险

本机 Go 测试不覆盖 Android 和 iOS 的交叉编译、绑定生成和安装包签名。这些平台的产物仍需分别验证。
