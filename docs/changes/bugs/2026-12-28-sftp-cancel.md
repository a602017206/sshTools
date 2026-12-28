# 大文件传输取消后停止读写并保留原件

## 背景

单个大文件上传与下载没有在读写循环检查取消。用原实现取消后回调仍报告完成。原先开始时即覆盖目标，异常中止可能留下残缺内容。

## 范围

在每块传输及提交前检查上下文，使用同目录暂存，完成关闭和更名后再通知成功。对单文件阻塞的远端请求做有限并发。上传和下载共用「传输任务」面板，上传完成后按原会话和目录刷新。

## 修改文件

`internal/ssh/sftp.go`、`internal/ssh/workbench_test.go`、`internal/service/sftp_service.go`、`frontend/src/App.svelte`、`frontend/src/components/FileManager.svelte`、`frontend/src/components/UploadTaskDialog.svelte`。

## 验证

先复现取消后仍完成，再在内存 SFTP 服务验证上传下载中止、原文件内容、临时文件清理和完成事件。桌面经真实跳板传输 256 MiB，分别在覆盖下载、覆盖上传中取消。核对原件与目标文件哈希、下载件字节、取消状态和临时文件清理。

## 剩余风险

同目录暂存需要可用空间和更名权限。旧服务器无 POSIX 更名扩展时采用备份与回退，非原子操作。网络彻底中断可能导致远端临时文件留存。取消在当前分块返回后生效，不自动续传。
