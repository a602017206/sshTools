# 移动端构建补齐 RocketMQ 间接依赖

## 背景

移动端使用主模块的服务层。引入 RocketMQ 消费代码后，移动端独立 Go 模块缺少两个间接依赖的记录，导致发布前的 `go test ./...` 在编译前失败。

## 范围

按主模块锁定的版本补齐 `github.com/emirpasic/gods v1.18.1` 和 `stathat.com/c/consistent v1.0.0`，保持现有 RocketMQ 版本和移动端业务逻辑。

## 修改文件

- `mobile/go.mod`
- `mobile/go.sum`
- `docs/changes/bugs/2026-12-22-mobile-rocketmq-dependencies.md`

## 验证

在 `mobile` 目录重现校验记录缺失。运行 `go test -mod=mod ./...` 补齐并通过，再次使用工作流原命令 `go test ./...` 通过。依赖文件仅新增两个间接依赖和三条校验记录。

## 剩余风险

移动端 Go 测试不覆盖各平台的交叉编译、打包和设备安装。后续更新主模块的服务层依赖时需要同时复查移动端模块。
