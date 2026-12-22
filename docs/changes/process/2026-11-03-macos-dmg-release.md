# macOS 发布新增 DMG 产物

## 背景

`.github/workflows/release.yml` 的 macOS 打包只产出 zip（`AHaSSHTools-macos-<arch>.zip`）。
用户下载后需要手动解压，还要在终端执行 `xattr -cr` 才能启动，对非技术用户门槛偏高。
部分用户习惯双击 DMG 后把应用拖入 `Applications` 的安装方式，因此需要在保留 zip 的同时增加 DMG 产物。

## 范围

仅调整发布流水线，不涉及应用功能代码：

1. `.github/workflows/release.yml`
   - `build` job 在 macOS 矩阵（darwin/arm64、darwin/amd64）中，`Package macOS` 之后新增步骤
     `Package macOS DMG`：
     - 用 `mktemp -d` 建临时目录，放入 `AHaSSHTools.app` 与指向 `/Applications` 的软链接；
     - 对镜像内的 app 再次 `xattr -cr` + `codesign --force --deep --sign -`，保证与 zip 中状态一致；
     - 用 `hdiutil create -fs HFS+ -format UDZO` 生成压缩镜像，文件名
       `AHaSSHTools-macos-<arch>-<版本>.dmg`（版本取自 `GITHUB_REF_NAME` 去掉前缀 `v`）；
     - 生成同名 `.sha256` 校验文件。
   - 上传 artifact 的 `path` 追加 `build/bin/*.dmg` 与 `build/bin/*.dmg.sha256`。
   - `release` job 的 `files` 列表追加两个架构的 `*.dmg` 与 `*.dmg.sha256`。
   - Release 说明中 macOS 段落改为优先推荐 DMG，并保留 zip 的说明与校验命令。

## 修改文件

- `.github/workflows/release.yml`
- `docs/changes/process/2026-11-03-macos-dmg-release.md`（本文件）

## 验证

- `python3 -c "import yaml, ..."` 解析 `.github/workflows/release.yml` 通过，jobs 为 `build/android/ios/release`。
- 新增步骤在解析结果中的顺序与 `if` 条件符合预期（`Package macOS DMG` 仅在 `matrix.os == 'darwin'` 时执行）。
- `scripts/test-release-workflow.sh` 通过（退出码 0），该脚本校验 release workflow 仍安装 Temurin JDK 21 且
  `jdbc-agent/gradle.properties` 未固定机器专属 `org.gradle.java.home`。
- 本机尝试复现 `hdiutil create -srcfolder ... -fs HFS+ -format UDZO` 流程，但被沙箱拦截：
  `mktemp`/`mkdir` 在 `$HOME` 下报 `Operation not permitted`，`hdiutil create` 报 `操作不被允许`，
  因此 DMG 生成步骤**未在本机验证**，需在推 tag 后由 macOS runner 实测。
  可在 runner 日志中检查该步骤输出的 `ls -lh *.dmg *.dmg.sha256`。
- 未在本机执行完整的 GitHub Actions 流水线；实际 `wails build` + 上传步骤需在推 tag 后由 CI 验证。

## 剩余风险

- DMG 与 zip 一样仍是 ad-hoc 签名、未公证。macOS Gatekeeper 在未安装过的情况下可能仍提示
  “无法验证开发者/已损坏”，Release 说明因此保留了 `xattr -cr` 的指引；彻底解决需要 Apple Developer
  签名与 notarization（见 `MACOS_SIGNING.md`）。
- DMG 文件名带版本号，与 zip 的命名风格不同；若有外部脚本按固定 URL 猜测 zip 名称不受影响，
  但按固定名称猜测 DMG 的脚本需要在发布后适配。
- `hdiutil` 仅存在于 macOS runner，本次新增步骤已用 `if: matrix.os == 'darwin'` 限定，不会影响其他平台。
