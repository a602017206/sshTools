# 快速关闭 SSH 时取消目录跟踪初始化

## 背景

在状态墙新建连接后立即关闭，延迟任务仍按会话 ID 发送目录跟踪命令，日志出现找不到会话。

## 范围

在初始化时绑定 SSH 会话实例，等待期间监听该会话的关闭信号。保留原命令和延迟。正常运行期间发生的写入错误仍记录到日志。

## 修改文件

`app.go`、`internal/service/session_service.go`、`internal/ssh/manager.go`、`internal/ssh/manager_test.go`、`scripts/desktop-ssh/run.sh`。

## 验证

`TestCWDTrackingFollowsOriginalSession` 覆盖已关闭实例、同 ID 新实例及正常初始化。桌面回归检查快速关闭后的应用日志，目录跟踪出错即判失败。

## 剩余风险

仍沿用原有 Shell 的 PROMPT_COMMAND 机制，未扩展其他 Shell 的支持。
