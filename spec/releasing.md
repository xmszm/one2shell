# 发行与 Windows 代码签名

## 本地打包

```sh
python scripts/package.py                 # 读取 app/mygo.json，构建并生成 build/release
python scripts/package.py --bump patch    # 升级 patch 版本并同步 README 后重新打包
python scripts/package.py --skip-build --windows-exe build/signed/one2shell.exe
```

- 版本号唯一来源：`app/mygo.json` 的 `version`。
- 每次打包会同步 `README.md` 的版本提示与包名，清空重建 `build/release/`，并生成 `SHA256SUMS.txt`。
- `--windows-exe` 用于把签名后的 Windows 可执行文件替换进发行 zip，同时重新生成 `NOTICE.txt` 与校验和。

## GitHub Actions 构建与签名

`.github/workflows/build.yml` 在 push / PR / 手动触发时：

1. 在 `windows-latest` 上运行 `app/` 与 `research/` 的测试；
2. 运行 `python scripts/package.py` 生成未签名发行包；
3. 上传 `one2shell.exe` 作为签名输入产物；
4. 如果配置了 SignPath 变量与密钥，则提交 SignPath Foundation 签名请求，校验签名后使用 `--skip-build --windows-exe` 重新打包；
5. 上传 `build/release/` 下的最终产物。

未配置 SignPath 时工作流正常运行，只是产物保持未签名。

## 申请 SignPath Foundation 免费签名

SignPath Foundation 为符合条件的公开开源项目免费提供受 Windows 信任的代码签名。

1. 仓库已有 `LICENSE`（MIT）并公开在 `xmszm/one2shell`。
2. 打开 https://signpath.org/apply ，用 GitHub 账号填写项目申请（说明 one2shell 是开源桌面终端、非商业项目）。
3. 审批通过后，在 SignPath 中为项目创建：
   - 一个 project；
   - 一个 signing policy（发布策略）；
   - 一个 artifact configuration：目标文件为 `one2shell.exe`（其余文件保留）。
4. 在 GitHub 仓库 Settings → Secrets and variables → Actions 中配置：
   - Secret：`SIGNPATH_API_TOKEN`（SignPath 生成的 API token）；
   - Variables：
     - `SIGNPATH_ORGANIZATION_ID`
     - `SIGNPATH_PROJECT_SLUG`
     - `SIGNPATH_SIGNING_POLICY_SLUG`
     - `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG`（如有）
5. 手动运行 Build 工作流。签名完成后，“Verify signature and repackage” 步骤会用 `Get-AuthenticodeSignature` 校验，并把签名后的 `one2shell.exe` 重新打进 `one2shell-<版本>-windows-x64.zip`。

如果 SignPath 审核未通过，备选方案：

- **Certum Open Source Code Signing**：面向开源项目的免费代码签名证书，需要按其要求提交项目材料，并可能需要硬件令牌或云签名工具；获批后可把签名步骤接入 CI 或配置 `app/mygo.json` 的 `windows.signCommand`。
- **Azure Trusted Signing**：按月付费，适合需要稳定受信签名的个人或小团队，也通过 CI 中的签名命令接入。

## macOS

macOS 无法免费获得受 Gatekeeper 默认信任的签名：需要 Apple Developer Program 的 Developer ID 并完成 notarization。当前 macOS 包保持未签名；在 Mac 上本地构建时 MyGo 默认做 ad-hoc 签名，仅够本机使用。
