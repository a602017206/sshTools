# 修复隧道管理入口和关联失效后的编辑

## 背景

侧栏未接受隧道分类，点击后退回全部资产。顶部切换在没有管理标签时也没有提供可选列表。隧道关联自身、服务器丢失或未保存密码时，状态查询无法正常展示原规则。

## 范围

统一两个入口，默认展开隧道分组。没有管理标签时，单条隧道直接显示规则，多条提供列表，空列表提供新建入口。打开管理页不会启动转发。查看规则不读取密码，关联错误时可直接编辑。修复编辑回填、隐藏主机校验和重复新增，保存前阻止关联自己或无效主机。标签状态指示跟随实际连接状态。原配置不自动迁移。

## 修改文件

- `frontend/src/stores.js`、`frontend/src/App.svelte`、`frontend/src/components/AssetList.svelte` 和 `frontend/src/components/TerminalPanel.svelte` 修复筛选、分组和管理入口。
- `frontend/src/components/TunnelWorkspace.svelte`、`frontend/src/components/AddAssetDialog.svelte` 修复关联失效提示与编辑、保存。
- `app.go`、`internal/service/tunnel_service.go` 分离运行状态与认证，增补保存前关联校验。
- `frontend/test/assetDomain.test.js`、`frontend/test/paneLayout.test.js` 和 `internal/service/tunnel_service_test.go` 补充回归测试。
- `frontend/build/assets/index.js`、`frontend/build/assets/index.css` 更新生产资源。
- 方案和实现分别见 `docs/designs/2026-12-23-tunnel-access.md` 与 `docs/development/2026-12-23-tunnel-access.md`。

## 验证

- `go test -v ./internal/service`、`go test ./...` 和 `git diff --check` 均通过。
- 前端 `node --test test/*.test.js` 共 474 项通过。单独执行终端剪贴板契约、选区及快捷键测试，23 项通过。
- 本机 Chrome 通过模拟 Wails 接口检查开发版和生产版。覆盖顶部及侧栏入口、零条与多条列表、单条失效关联、编辑和保存、模拟启停、切换 SSH 会话和新增仅提交一次。
- macOS arm64 本地版 `v0.0.28-local.20261223.1811` 构建成功。临时签名、ZIP 解压复核、DMG 完整性和两份 SHA-256 校验通过。未发布到 GitHub。

## 剩余风险

未使用真实凭据进行远程转发。失效的旧关联需要用户确认目标 SSH 服务器后保存，应用不会推断目标主机。模拟检查无法确认远端服务器的实际认证和端口可用性。
