# SSH 本地端口转发实施计划

目标：按已确认设计，在当前 SSH 会话管理内存中的本地转发规则。
架构：会话拥有转发管理器，关闭资源时统一回收；Wails 提供规则操作接口；独立 Svelte 面板复用当前会话。
技术栈：Go、现有 SSH Dial、Svelte、Wails，不新增依赖。

## 步骤一：后端测试与转发实现
新增 internal/ssh/forward_test.go 和 internal/ssh/forward.go。先测试参数校验、字节转发及停止释放端口，再实现固定回环监听、并发连接跟踪及关闭保护。运行 go test ./internal/ssh。

## 步骤二：会话和应用接入
修改 internal/ssh/manager.go，为 ManagedSession 增加转发管理器并在 closeManagedResources 中先关闭转发。新增 app_forward.go，导出列表、创建、启动、停止和删除接口。运行 SSH 包测试及 go test ./internal/service -v。

## 步骤三：前端面板
新增 frontend/src/components/PortForwardPanel.svelte，在 frontend/src/components/TerminalPanel.svelte 的 SSH 会话工具栏添加入口。通过 window.wailsBindings 调用后端，提供字段校验、列表、错误与状态刷新，不修改终端复制粘贴。同步 frontend/src/main.js 的绑定入口（以实际绑定初始化位置为准）。

## 步骤四：验证与记录
运行前端生产构建和剪贴板三项契约测试，检查差异，补充 docs/development 与 docs/changes/features 的中文实现说明。真实 SSH 与桌面操作无法自动验证时明确记录，不宣称已验证。

执行方式：当前会话顺序执行，不另开代理，不提交用户已有改动。
