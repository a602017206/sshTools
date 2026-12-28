# 容器诊断与隧道使用指南

## 背景

排查容器重启、退出和内存问题需要多项 Inspect 信息。隧道建立后，还需要确认在哪台机器使用监听地址。

## 范围

容器概览展示健康、退出码、异常、重启策略、配额与起止时间，支持刷新和复制诊断。环境变量按名称过滤，默认隐藏值。隧道规则增加方向说明、客户端连接示例与独立 OpenSSH 转发示例。

## 修改文件

- `internal/docker/types.go`、`internal/docker/container_ops.go`、`internal/docker/container_ops_test.go` 和 `frontend/wailsjs/go/models.ts`。
- `frontend/src/components/DockerContainerDetail.svelte`、`TunnelWorkspace.svelte`、`frontend/src/lib/dockerWorkspace.js`、`tunnelRules.js`、`frontend/test/operationsDesk.test.js` 和 `frontend/build/assets/` 的生产资源。

参见[工作台设计](../../designs/2026-12-26-operations-workbench.md)和[实现与验证记录](../../development/2026-12-26-operations-workbench.md)。

## 验证

通过 Docker HTTP 测试检查 Inspect 字段映射。浏览器模拟相同短 ID、过期响应、403、容器替换与删除、变量隐藏及重试。验证隧道窄窗、编辑、启动、切换和本地客户端示例。单元测试覆盖远程、动态、IPv6 和非法参数。

## 剩余风险

资源配额只展示 Inspect 返回的字段。环境变量遮盖仅作用于展示。客户端类型按端口推断，非标准端口需自行核对。没有发起真实远程连接。
