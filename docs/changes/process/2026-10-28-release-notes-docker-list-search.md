# release.yml 更新说明改为 Docker 列表搜索

## 背景

上一版发版说明（状态墙、批量执行、Docker 一至三期、下载进度等）已随正式发布出去。下一版需换成本次新功能说明。

## 范围

- 清空 `release.yml` 中已发布的「新增 / 修复 / 优化」条目。
- 写入 Docker 工作区四 Tab 列表搜索说明。
- 不改发版流程与产物列表。

## 修改文件

- `.github/workflows/release.yml`
- `docs/changes/process/2026-10-28-release-notes-docker-list-search.md`（本文件）

## 验证

- 人工核对 `body` 仅含版本号、时间与搜索框相关新增功能条目。

## 剩余风险

- 发版说明仅在打 tag 触发 release 时生效；本地未跑 workflow。
