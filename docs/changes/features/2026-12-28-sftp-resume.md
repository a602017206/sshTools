# SFTP 暂停与双向断点续传

## 背景

大文件传输中断后需要接续已完成的数据，并避免错误覆盖正式文件。

## 范围

在「传输任务」中暂停，在「历史」中继续或取消。保存已写入的偏移和断点版本，以整条连接路径、指纹、账号、传输方向与两端路径隔离。续传前检查文件属性、本地已传部分的 SHA-256 和远端三个区段。整个文件提交后才替换正式文件，批量上传跳过已完成文件。

## 修改文件

`internal/ssh/{sftp,sftp_resume,sftp_resume_test,transfer,workbench_test}.go`、`internal/service/sftp_service.go`、`app.go`、`frontend/wailsjs/go/main/App.{js,d.ts}`、`frontend/wailsjs/go/models.ts`、`frontend/src/components/{FileManager,UploadTaskDialog}.svelte`、`frontend/src/stores/uploadStore.js`、`frontend/test/transferResume.test.js`、`README.md`。

## 验证

回环 SSH 实测双向暂停、续传、覆盖取消。断点隔离、内容变化、重复传输与过期任务保护使用 Go 测试验证。桌面双跳使用 256 MiB 随机文件，核对递增的续传偏移、往返内容及目标端 SHA-256。

## 剩余风险

远端抽样不能保证发现未抽中区域的等长同时间改动。任务历史仅保留在当前进程，重启后需要重新选择原路径。进程被强制终止、磁盘满或取消时链路不可用可能留下暂存件。
