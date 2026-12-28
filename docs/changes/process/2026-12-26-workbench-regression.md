# 工作台分层回归测试

## 背景

单个函数测试难以发现切换目标、异步刷新和真实协议传输中的问题。

## 范围

增加浏览器、回环 SSH、临时数据库和缓存测试入口。将真实服务、模拟接口及未覆盖的平台分开记录。

## 修改文件

- `frontend/package.json`、`frontend/package-lock.json`、`frontend/e2e/workbench.test.js`
- `internal/ssh/workbench_test.go`、`internal/service/workbench_integration_test.go`、`flutter_ui/test/widget_test.dart`
- [回归设计](../../designs/2026-12-26-workbench-regression.md)、[报告与运行方法](../../development/2026-12-26-workbench-regression.md)

## 验证

Go 主模块 469 项、移动模块 2 项、前端 490 项、浏览器 11 项、Java 10 项、真实服务及驱动集成 6 项、Flutter 2 项通过。竞态检测、静态检查、发布流程脚本检查及 macOS arm64 本地构建和包校验通过。

## 剩余风险

浏览器需本机 Chrome。扩展集成测试缺少端口或驱动配置时可能跳过，需核对详细结果。真实外部集群、其他桌面平台及移动真机仍需独立验收。
