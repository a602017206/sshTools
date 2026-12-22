# 发布说明改为文件管理多选

## 背景
本次 GitHub Release 需要展示文件管理多选功能，不再展示之前的 Docker 列表搜索更新内容。

## 范围
仅替换发布工作流正文中的更新内容；保留版本信息、各平台下载说明、构建流程与附件配置。

## 修改文件
- `.github/workflows/release.yml`：更新内容改为文件多选、批量下载及多文件上传提示，并注明不支持目录递归下载。
- `docs/changes/process/2026-11-05-release-notes-file-multi-select.md`：记录此次发布文案调整。

## 验证
检查差异，确认旧更新内容已移除，新文案与实现范围一致；执行 `git diff --check`。仅修改发布文案，不执行应用构建。

## 剩余风险
尚未触发 GitHub Actions 或修改线上已发布的 Release；新文案随后续工作流发布生效。
