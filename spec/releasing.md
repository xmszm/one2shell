# 发行流程

## 本地打包

```sh
python scripts/package.py                 # 读取 app/mygo.json，构建并生成 build/release
python scripts/package.py --bump patch    # 升级 patch 版本并同步 README 后重新打包
python scripts/package.py --bump minor    # 可换用 minor / major
python scripts/package.py --skip-build    # 复用 build/native 重新组装
python scripts/package.py --smoke         # 打包后解压 Windows 包运行 --smoke 自检
```

- 版本号唯一来源：`app/mygo.json` 的 `version`。
- 每次打包会同步 `README.md` 的版本提示与包名，清空重建 `build/release/`，并生成 `SHA256SUMS.txt`。
- 输出：
  - `build/release/one2shell-<版本>-windows-x64.zip`
  - `build/release/one2shell-<版本>-macos-intel.zip`
  - `build/release/SHA256SUMS.txt`

## GitHub Actions

`.github/workflows/build.yml` 在 push / PR / 手动触发时，在 `windows-latest` 上运行 `app/` 与 `research/` 的测试，然后执行 `python scripts/package.py`，并上传 `build/release/` 下的产物作为工作流 artifact。

## 签名状态

当前发行包**未做代码签名**：

- Windows：首次运行若出现 SmartScreen 提示，选择「更多信息 → 仍要运行」。
- macOS：未做 Developer ID 签名及公证，必要时右键打开；在 Mac 上本地构建时 MyGo 默认做 ad-hoc 签名，仅够本机使用。
