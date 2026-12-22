# 文件管理多选实现计划

**目标：** 按已确认设计增加复选框、组合键多选及批量下载，复用上传多文件接口。

**架构：** 新增无框架依赖的选择及批量下载辅助模块，由 FileManager.svelte 统一调用。保持后端与终端不变。

**技术栈：** Svelte、JavaScript、Node 内置测试。

## 执行步骤
1. 新增 frontend/test/fileManagerSelection.test.js，覆盖普通选择、切换、连续区间、上级目录排除、右键保留及下载过滤；运行 node --test test/fileManagerSelection.test.js 确认缺失模块导致失败。
2. 实现 frontend/src/lib/fileManagerSelection.js，选择按显示顺序，批量下载只选择一次目录并逐一订阅任务；重跑测试。
3. 修改 frontend/src/components/FileManager.svelte 接入状态、复选框、全选、取消、选择数量、工具栏和右键批量下载，切换路径清理选择。上传继续调用 SelectUploadFiles 并提示可多选。
4. 如需适配右键下载可用状态，仅改 FileManagerContextMenu.svelte 对应下载属性，不扩展其他批量操作。
5. 运行文件管理相关 Node 回归测试和 npm run build；检查 git diff --check，补充 docs/development 与 docs/changes/features 中文文档，说明原生对话框及真实 SFTP 尚需人工验证。
