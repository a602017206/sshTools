# 修复 Redis 和 Elasticsearch 无认证连接被表单拦截

## 背景

两个临时服务的真实驱动测试通过，但添加连接时只能输入密码，未开启认证的服务不能用当前配置完成测试和保存。

## 范围

在已有认证选项中启用无认证。新建时保留密码模式。无认证清空用户名和密码，重新连接不再发送旧用户名。Redis 的密码模式可填写 ACL 用户名，Elasticsearch 密码模式仍校验用户名。

## 修改文件

- `frontend/src/lib/nativeDatabaseTypes.js`
- `frontend/src/components/AddAssetDialog.svelte`
- `frontend/src/App.svelte`
- `frontend/test/nativeDatabaseTypes.test.js`
- `scripts/desktop-middleware/scenarios.js`

## 验证

原生数据库类型单测检查密码和无认证两种模式。原生 WebView 验证新连接表单默认显示密码框，切换无认证后测试、保存、双击连接成功，分别读写真实 Redis 和 Elasticsearch 实例。

## 剩余风险

本轮测试的两个实例仅向本机回环地址开放，无认证用于已关闭认证的环境。未实测生产 Redis ACL 权限组合、ES API Key 和证书认证。
