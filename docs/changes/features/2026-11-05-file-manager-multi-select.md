# 文件管理多选与批量下载

## 背景
文件列表原来只能单选，下载工具栏未接入操作，难以一次处理多个文件。上传原生对话框已有多选能力，需要明确提示并保留现有传输流程。

## 范围
增加复选框、Ctrl/Cmd 点击切换、Shift 连续选择、全选和取消全选；工具栏及右键支持批量下载选中的普通文件，只选择一次本地目标目录。右键已选项目保留选择，切换路径或会话清空选择，刷新时剔除失效项目。上传继续复用 SelectUploadFiles。
不增加目录递归下载，不修改后端及终端，不扩展其他右键操作。

## 修改文件
- frontend/src/components/FileManager.svelte
- frontend/src/components/FileManagerContextMenu.svelte
- frontend/src/lib/fileManagerSelection.js
- frontend/test/fileManagerSelection.test.js
- docs/designs/2026-11-05-file-manager-multi-select.md
- docs/plans/2026-11-05-file-manager-multi-select.md
- docs/development/2026-11-05-file-manager-multi-select.md
- docs/changes/features/2026-11-05-file-manager-multi-select.md

## 验证
辅助模块按先失败后通过的方式实现；文件管理相关 19 项 Node 测试通过。独立 Vite 生产编译通过。完整 npm run build 的 Vite 阶段通过，但 JDBC Gradle 阶段因沙箱无法访问用户目录下 Gradle 锁文件而失败，完整打包未验证通过。最终回归命令：

```sh
cd frontend
node --test test/fileManagerSelection.test.js test/fileManagerContextMenu.test.js test/fileDropUpload.test.js
npx vite build --outDir /tmp/sshtools-multi-select-vite-final
```

## 剩余风险
尚未在真实 SSH/SFTP 会话与桌面原生文件选择对话框中执行端到端验收；操作清单见实现说明。目录不会被递归下载。构建保留现有警告，JDBC staging 的 Gradle 权限问题未在本次功能中处理。
