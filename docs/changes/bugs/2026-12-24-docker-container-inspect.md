# Docker 容器详情返回 404 时刷新列表并核对实例

## 背景

用户打开 SSH Docker 容器详情后看到两处相同的 404 报错。此前列表仅返回短 ID，详情请求失败后界面仍保留可能已经失效的容器行。

## 范围

容器列表增加完整 ID，保留短 ID 展示。明确找不到容器时仅更新一次列表并核对原 ID。原实例仍在时重试一次详情，否则关闭失效侧栏并提示。其他详情错误保留在侧栏供手动重试。未改动远程引擎配置或容器生命周期。

## 修改文件

- `internal/docker/types.go`、`internal/docker/client.go`、`internal/docker/cli_parse.go`、`internal/service/docker_service.go` 传递完整 ID。
- `frontend/wailsjs/go/models.ts`、`frontend/src/lib/dockerWorkspace.js`、`frontend/src/components/DockerWorkspace.svelte`、`frontend/src/components/DockerContainerDetail.svelte` 更新数据模型、选中目标和失败恢复。
- `internal/service/docker_service_test.go`、`frontend/test/dockerWorkspace.test.js` 增补回归检查。
- `frontend/build/assets/index.js`、`frontend/build/assets/index.css` 同步生产资源。
- 设计和实现见 `docs/designs/2026-12-24-docker-container-inspect.md`、`docs/development/2026-12-24-docker-container-inspect.md`。

## 验证

- `go test -v ./internal/service` 和 `go test ./...` 通过，覆盖 SSH 模拟通道和命令行回退。
- 前端 `node --test test/*.test.js` 共 478 项通过。生产前端模拟接口验证行菜单、同短前缀、日志完整 ID、瞬时 404、同名重建、列表清空、快速切换、重复点击、403 与手动重试。
- macOS arm64 本地版 `v0.0.28-local.20261224.1349` 构建完成，临时签名、ZIP 解压、DMG 完整性和 SHA-256 校验通过。未推送标签或发布。

## 剩余风险

没有连接用户的实际远程引擎，无法追溯截图中的容器是否在点击前被清理。若引擎持续列出该 ID 但拒绝返回详情，界面将保留错误，供检查引擎和访问权限。
