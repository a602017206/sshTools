# 四库真实实例回归报告

2026 年 12 月 27 日在 macOS arm64 执行。使用 Go 服务、JDK 21、项目构建的 JDBC 代理、项目内置驱动配置及本机已安装驱动。MongoDB 使用应用原生 Go 驱动。测试设计见[四库回归设计](../designs/2026-12-27-live-databases.md)。

## 结果

| 实际服务端 | 驱动及环境 | 验证结果 |
| --- | --- | --- |
| PostgreSQL 16.16 | PostgreSQL JDBC 42.7.7 | 通过。原始四条加列、重复加列、跨库函数查询均验证成功 |
| KingbaseES V008R006C009B0014 | 金仓 JDBC 8.6.1，PG 兼容模式，关闭 ENABLE_CI | 通过。真实金仓内核可在选中模式内执行原始四条带 IF NOT EXISTS 的加列语句 |
| openGauss Lite 6.0.0，构建 aee4abd5 | openGauss JDBC 6.0.0 | 通过。确认服务端拒绝条件加列时应用显示针对性提示，随后测试显式使用普通 ADD COLUMN 加列成功 |
| MongoDB 7.0.50 | Go Driver v2，admin 认证 | 通过。验证库、集合、查询、排序分页、增删改、重复主键、旧快照拒绝和扩展 JSON 类型保留 |

脚本从空环境重新执行，关系库三个子测试和 MongoDB 测试全部通过，没有跳过。另有 Go 主模块 474 个顶层用例通过，包含服务层 264 项。全量竞态检测与带 integration 标签的静态检查通过。Java 10 项、H2 端到端和代理异常恢复测试通过。

## 如何判定

- 三个关系库在两个模式创建同名表，通过独立编辑器连接执行未限定表名的 SQL，核对四个新字段、默认值、影响行数为 0 和 1、事务回滚、主键、字段说明、主连接与另一标签的隔离。不存在的模式必须拒绝打开。
- 另建名称只差一个字符的模式，验证模式名中的下划线不会引入其他模式的表。再建临时数据库，在相同模式及表名下创建不同字段，检查跨库读取的模式、列与主键。能删除临时库也验证了短连接及时释放。
- MongoDB 读回 ObjectId、日期、Decimal128 及超过 JavaScript 安全整数范围的 Int64。含嵌套字段的数字发生等值异型变更后，以旧内容替换或删除均应失败。数组中含点号的字段也验证了类型变化。
- 安装包内暂存的 MetadataServiceImpl.class 与通过测试的编译结果逐字节一致。构建版本为 `v0.0.28-local.20261227.1149`，仅供本地使用，未推送标签。

## 运行方法

使用本机 ARM64 Docker 和 Unix 套接字，设置 JDK 21 环境。驱动目录默认是 `$HOME/.sshtools/drivers`，可用 `QA_JDBC_ROOT` 覆盖。需要上述三个驱动各自版本下的 jars 目录。脚本仅读取驱动，不加载已保存连接或密码。

```sh
./scripts/test-live-databases.sh
./scripts/test-jdbc-agent.sh
go test -count=1 -v ./internal/service
go test -count=1 -v ./...
go test -race -count=1 ./...
go vet -tags=integration ./...
```

脚本使用隔离网络、动态回环端口、随机口令和临时存储。金仓使用[社区封装的 ARM64 镜像](https://hub.docker.com/r/huas/kingbase/tags)，运行原生内核。openGauss 7 候选镜像缺少运行库，6.0 标准版的内存表引擎因本机虚拟机缺少 NUMA 拓扑而初始化失败。最后使用[官方 Lite 6.0.0 发行包](https://opengauss.obs.cn-south-1.myhuaweicloud.com/6.0.0/openEuler22.03/arm/openGauss-Lite-6.0.0-openEuler22.03-aarch64.tar.gz)，在隔离的 ARM64 Linux 容器中运行包内的数据库程序。可用 `QA_OPENGAUSS_LITE` 指向本地原始压缩包。安装时核对包内二进制摘要，复测脚本额外校验固定归档摘要。

退出时仅回收本项目的容器、卷和网络，通常保留镜像以便重跑。本轮还按摘要清除了本轮新拉取的镜像并将 Docker Desktop 恢复到关闭状态。

## 适用范围

本轮验证后端真实请求及本地构建。未逐个操作桌面图形界面，未测试金仓 Oracle 兼容模式、openGauss 标准版、集群切换或生产权限策略。MongoDB 的特殊字段访问使用 $getField，未覆盖旧版服务端。未操作业务数据。
