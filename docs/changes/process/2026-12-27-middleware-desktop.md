# 五个工作区的原生桌面真实实例回归

## 背景

已有真实服务测试直接使用后端，无法判断桌面添加连接是否可用、密码处理是否一致及编辑器操作是否真正改变服务数据。

## 范围

为现有真实实例入口增加可选的原生桌面模式。提取数据库回归使用的临时 Wails 构建和界面操作。只在数据库测试副本替换文件选择对话框。在中间件模式用真实的窗口、应用绑定和驱动执行操作，再使用服务命令或 HTTP 复核。

## 修改文件

- `scripts/test-live-middleware.sh`
- `scripts/live-middleware.compose.yml`
- `scripts/desktop-qa/{build.sh,controls.js,runner.go.in}`
- `scripts/desktop-db/{build.sh,runner.go.in,scenarios.js}`
- `scripts/desktop-middleware/{fixtures.sh,run.sh,scenarios.js,verify.sh}`
- `docs/designs/2026-12-27-middleware-desktop.md`
- `docs/development/2026-12-27-middleware-desktop.md`

## 验证

运行 `./scripts/test-live-middleware.sh --desktop`，完成 11 个真实后端用例、五个桌面工作区和五项外部复核。独立编译共用入口的数据库模式，核对系统文件选择替换范围与前端构建内容。随后将临时 TTY 容器的 `/data` 改用 tmpfs，单独验证中文日志和容器删除后无新增匿名卷。具体命令、结果和边界见[原生回归记录](../../development/2026-12-27-middleware-desktop.md)。

## 剩余风险

原生入口要求 macOS 图形环境与本机 Docker。控件名称或选择器变化需同步维护，临时环境需要可用端口。数据库入口做构建与脚本校验，本次没有重新启动四种数据库。未验证生产集群及远程 SSH。
