# 发行与自动更新

## 本地打包

在仓库根目录运行：

```sh
go -C app run ./cmd/package                 # 构建并生成 build/release
go -C app run ./cmd/package --bump patch    # 升级 patch 版本、同步 README/CHANGELOG 后重新打包
go -C app run ./cmd/package --bump minor    # 也可用 minor / major
go -C app run ./cmd/package --skip-build    # 复用 build/native 重新组装
go -C app run ./cmd/package --smoke         # 打包后解压 Windows 包运行 --smoke 自检
go -C app run ./cmd/package --upload        # 上传到对应 tag 的 GitHub 草稿发布（需 gh 与密钥）
```

打包工具位于 `app/cmd/package`，只依赖 Go 标准库；它调用 `go tool mygo build` 完成应用构建，再负责发行包组装。

- 版本号唯一来源：`app/mygo.json` 的 `version`。
- 每次打包会同步 `README.md` 的版本提示与包名，要求 `CHANGELOG.md` 中存在当前版本的 `## [<版本>]` 章节，并清空重建 `build/release/`、生成 `SHA256SUMS.txt`。
- `--bump` 在 `CHANGELOG.md` 顶部为新版本插入 `- 待补充` 占位章节，发布前需要补全内容。
- 输出：
  - `build/release/one2shell-<版本>-windows-x64.zip`
  - `build/release/one2shell-<版本>-macos-intel.zip`
  - `build/release/one2shell-setup-<版本>-amd64.exe`（Windows NSIS 安装包，构建机有 NSIS 时生成）
  - `build/release/one2shell-<版本>-amd64.dmg`（macOS 磁盘映像，在 macOS 上构建时生成）
  - `build/release/SHA256SUMS.txt`
  - 设置 `MYGO_UPDATER_PRIVATE_KEY`（或 `updates.privateKey`）时，`build/native/` 还会生成 `one2shell-<版本>-<platform>.tar.gz`、增量更新、`update-<platform>.json` 和 `install.sh`。

## GitHub Actions

- `.github/workflows/build.yml`：push / PR / 手动触发时在 `windows-latest` 上运行 `app/` 与 `research/` 测试、执行 `go -C app run ./cmd/package`，并上传 `build/release/` 产物。
- `.github/workflows/release.yml`：推送 `v<版本>` 标签时在 `macos-latest` 上校验标签与 `version` 一致，携带 `MYGO_UPDATER_PRIVATE_KEY` 运行 `go -C app run ./cmd/package --upload`，由 MyGo 上传更新归档、清单与安装脚本，再上传 zip 发行包并发布 GitHub Release（版本号含 `-` 时标为预发布）。

## 自动更新

在 `app/mygo.json` 的 `updates` 中配置：

- `publicKey`：`mygo keygen` 生成的公钥（随应用编译，用于校验更新签名）。
- `github`：`xmszm/one2shell`，从 GitHub Releases 读取更新清单。
- `changelog`：`../CHANGELOG.md`，版本章节作为更新说明。

应用内使用 `mygo.Use(updater.Plugin)`（`app/main.go`），启动 10 秒后在后台检查更新，若有新版本会显示更新说明并支持安装、稍后提醒或跳过，安装后重启生效。更新签名密钥与 Windows 代码签名是两套体系；私钥 `mygo-update.key` 只保存在本地和仓库机密 `MYGO_UPDATER_PRIVATE_KEY` 中，不能提交进仓库，丢失后已安装的应用将无法再接受新版本更新。

## 签名状态

当前发行包**未做代码签名**：

- Windows：首次运行若出现 SmartScreen 提示，选择「更多信息 → 仍要运行」。
- macOS：未做 Developer ID 签名及公证，必要时右键打开；在 macOS runner 上构建时会做 ad-hoc 签名，仅够本机与本机更新使用。
