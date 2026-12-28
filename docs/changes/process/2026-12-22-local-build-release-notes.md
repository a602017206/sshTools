# 清空上次更新日志并构建本地 macOS 包

## 背景

上次发布的功能说明仍写在工作流中。本次只为本机打包，避免下一次发布沿用旧版本的更新日志。

## 范围

删除 v0.0.27 的四段更新日志，保留动态标题、下载说明、标签触发条件和全部构建与发布任务。未创建或推送标签，未修改已发布的 GitHub Release。

从包含字段搜索与 Schema 修复的工作区源码副本构建 macOS arm64 生产包。在构建副本中将产品版本设为 `0.0.28`，注入 `main.Version=v0.0.28-local.20261222.1745`。仓库中的 `wails.json` 保持原样。

## 修改文件

- `.github/workflows/release.yml` 删除旧日志。
- `docs/changes/process/2026-12-22-local-build-release-notes.md` 记录本次本地构建与验证。
- `build/bin/` 存放本地应用、DMG、ZIP 及校验文件，不纳入版本控制。

## 验证

解析修改前后的 YAML 并比较，确认仅删除旧日志。通过 `bash scripts/test-release-workflow.sh`、前端 417 项测试、`go test ./internal/service -v` 和 `go test ./...`。核对应用架构和版本，验证应用及 ZIP 解压后的临时签名、DMG 镜像和两个压缩包的 SHA-256 校验值。

## 剩余风险

本地包采用临时签名，未经 Apple 公证。未执行其他平台构建或 GitHub 线上发布。下一次正式发布前需补充当期更新日志。
