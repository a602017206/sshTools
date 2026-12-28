# 移动端回归入口和上传生命周期

## 背景

原组件测试引用失效包名。分析还发现文件选择器返回时可能访问已销毁的页面，以及过时的网络适配器接口。

## 范围

用实际应用页面和替代仓库测试导航。等待选择文件后校验页面挂载状态，使用 Dio 的 IOHttpClientAdapter 保留直连策略，简化异常类的父类参数传递。

## 修改文件

- `flutter_ui/test/widget_test.dart`
- `flutter_ui/lib/presentation/screens/sftp/sftp_screen.dart`
- `flutter_ui/lib/data/datasources/remote/api_client.dart`

## 验证

Flutter 3.38.5 隔离副本中，宽度 390 和 800 两个组件场景均通过。每个场景访问五个页面并验证返回会话页时重新读取列表。`flutter analyze --no-pub` 无问题。

## 剩余风险

使用临时解析的依赖，保留仓库锁文件原状。尚未在真机验证文件选择器、网络代理与原生插件。
