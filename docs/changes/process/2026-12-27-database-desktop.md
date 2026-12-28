# 四种真实数据库的桌面回归入口

## 背景

原服务层回归验证了驱动、连接与数据库行为。库和模式从树节点传入新查询、表格使用的实际会话、导入映射和下载文件内容等仍需在真实桌面组件上验证。

## 范围

给现有脚本增加可选的 `--desktop` 参数。先执行服务集成测试，再编译并启动临时 Wails 程序，按可见界面结果判定成功。临时主目录只放测试配置和三个驱动副本，数据留在本轮容器中。生产源码和桌面控制接口不包含测试入口。

## 修改文件

- `scripts/test-live-databases.sh`
- `scripts/desktop-db/{build.sh,run.sh,runner.go.in,scenarios.js,verify_exports.py}`
- `docs/designs/2026-12-27-database-desktop.md`
- `docs/development/2026-12-27-database-desktop.md`
- `docs/changes/process/2026-12-27-database-desktop.md`

## 验证

在 macOS arm64 运行 `./scripts/test-live-databases.sh --desktop`。四库服务测试和桌面场景通过，使用 Python 独立回读三种格式共九份文件。执行 `bash -n`、`node --input-type=module --check`、`gofmt -l`、`git diff --check`。运行方法、实际版本、测试范围与本地包校验见[开发记录](../../development/2026-12-27-database-desktop.md)。

## 剩余风险

脚本依赖 macOS 桌面、ARM64 Docker、Java 21 及可用驱动。控件选择依赖当前应用的标签与界面结构。原生文件对话框用临时路径代替，系统交互和不同发行版本仍需单独验证。
