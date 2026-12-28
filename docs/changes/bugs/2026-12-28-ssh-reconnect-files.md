# 自动重连后文件面板和目录丢失

## 背景

双跳实测时上传阶段断网，SSH 和文件传输恢复后右侧面板仍被折叠，需要重新选择工作目录。

## 范围

自动重连期间保留当前会话的面板状态和 SFTP 目录，清除旧选择，重连后重新列出文件。延迟响应不得覆盖其他目录，旧会话建立的 SFTP 客户端不得写入新会话。全局任务监听独立于文件面板的挂载状态。

## 修改文件

`frontend/src/App.svelte`、`frontend/src/components/{FileManager,UploadTaskDialog}.svelte`、`frontend/src/stores/uploadStore.js`、`frontend/test/transferResume.test.js`、`internal/ssh/manager.go`、`app.go`、`scripts/desktop-ssh/multi.js`。

## 验证

修复前双跳续传后找不到文件面板。修复后保留原会话的工作目录，直接选中远端文件下载并逐字节验证。

## 剩余风险

主动关闭标签或停止自动重连后不会强制重开面板。目录跟踪开启时目录仍可随新 Shell 改变。
