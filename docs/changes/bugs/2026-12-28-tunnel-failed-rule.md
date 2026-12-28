# 隧道保留首次监听失败的规则

## 背景

配置五条规则，其中一条端口被占用时界面显示 4/4，失败项缺失，无法从列表重试。

## 范围

引擎在监听前登记有效规则，保存错误和配置顺序。成功重试后清空错误，删除时同步移除顺序记录。

## 修改文件

`internal/tunnel/engine.go`、`internal/tunnel/runtime_test.go`、`scripts/desktop-ssh/scenarios.js`。

## 验证

加强 `TestRuntimeSingleRuleFailureIsIsolated`，先复现缺项，再验证顺序、错误、释放端口与重试。桌面测试以真实转发端点核对单条启停、冲突及其他规则的流量。

## 剩余风险

规则格式校验仍在监听之前。跨主机防火墙、网络长时间中断后的行为未覆盖。
