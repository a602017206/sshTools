# 修复 RabbitMQ 不保存密码时重新打开报 403

## 背景

用户自定义账号在添加连接时测试成功。未勾选保存密码时，双击连接跳过密码提示，客户端尝试使用默认口令，RabbitMQ 返回 403。

## 范围

区分无认证选项与密码模式。密码模式没有已存密码时复用应用的连接密码对话框。取消后续保存仍允许本次连接。无认证选项明确提示当前驱动会使用默认访客账号。

## 修改文件

- `frontend/src/lib/nativeDatabaseTypes.js`
- `frontend/src/components/AddAssetDialog.svelte`
- `frontend/test/nativeDatabaseTypes.test.js`
- `scripts/desktop-middleware/scenarios.js`

## 验证

在 RabbitMQ 4.4.2 复现 403。修复后在桌面端分别验证保存凭据后打开、未保存时重新输入、拒绝保存后继续连接并查看队列详情。密码要求与空密码判断有前端单测。

## 剩余风险

已有选择密码模式的连接若未保存密码，会在打开时提示输入。使用默认访客账号时仍需服务端允许。未验证自定义虚拟主机的权限矩阵。
