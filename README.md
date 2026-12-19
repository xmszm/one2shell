<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="app/brand/mark-light.svg">
    <img src="app/brand/mark.svg" width="96" alt="one2shell logo">
  </picture>
</p>

<h1 align="center">one2shell</h1>

一个原生桌面终端，把会话里启动的长期任务收进右侧栏：主会话继续交互，每个任务有独立的输出视图，并且可以只停止选中的任务，不打断其他任务和当前终端。

使用 Go、[MyGo](https://github.com/egoist/mygo) Native UI 与 Ghostty VT 实现，不使用 WebView，不内嵌 AI，也不重画 CLI 的对话界面。当前版本 `0.1.13`。

## 为什么需要它

在终端里运行 Pi 等 CLI 工具时，它们会启动 dev server、watcher、测试等常驻任务。在普通终端里，这些任务的输出和主会话混在一起，停止时也容易误伤其他进程。

one2shell 只管理**明确交给它的命令**：

- 哪些任务还在运行、运行了多久、日志里出现了哪个本机端口；
- 选中任务后在右侧原位查看它的完整输出，可返回列表；
- 只结束选中的任务组，其他任务和主终端继续工作；
- 无任务时侧栏自动隐藏，首个长期任务出现时自动展开，也可手动固定或收起。

它不是操作系统任务管理器，也不会自动代理系统里其他程序的进程。

## 功能

- **真实终端**：左侧直接连接 PowerShell / 系统 Shell 的 PTY，支持多标签切换过渡、中英文显示、滚动与常见主题；复制文件后可在终端粘贴为文件路径；输入法组合与候选窗会跟随全屏 TUI（例如 Pi）绘制在输入行的光标。
- **独立任务侧栏**：右侧仅显示运行中的长期任务，短命令不进入列表，任务结束后自动移除；输出为只读管道视图，不接管输入，也不新增第三栏。侧栏展开与收起带宽度过渡动画，可拖动分隔线调整宽度。
- **会话隔离**：侧栏随标签页切换，只显示当前会话的任务；每个终端标签有独立的本地监听器和随机令牌。
- **显式托管入口**：通过 `ONE2SHELL run ...` 启动的命令由程序代理，同时向终端和侧栏提供输出。
- **原生外观与设置**：遵循系统窗口习惯，支持主题、字体、透明度、光标、侧栏行为等设置，并保存到用户配置目录。Windows 默认开启「低内存模式」：使用 CPU 渲染并关闭默认装饰壁纸，空闲内存约占 50MB；可随时在设置中关闭以恢复 GPU 渲染与壁纸。
- **应用内更新与下载加速**：通过 GitHub Releases 检查新版本，发现更新后标题栏应用图标右侧出现更新图标，点击弹窗查看更新说明并确认安装；下载完成后图标变为「重启」并提示是否立即重启。设置中可开启「下载加速」（默认关闭）：更新归档或增量更新在 GitHub 下载失败时改走 `gh-proxy.com` 镜像；更新清单不经过镜像，清单与归档仍按内置 Ed25519 公钥验签。
- **Windows 动画安装程序**：原生 MyGo 深色中文向导，带应用 Logo、页面过渡动画、进度动画、自定义安装目录与桌面快捷方式选项；安装后自动注册 Win+R 命令 `one2shell` 和 `o2s`。
- **系统托盘**：托盘图标提供「显示窗口」「新建窗口」「设置」「检查更新」「退出」菜单；可在设置中开启「关闭窗口时最小化到托盘」，保持后台任务继续运行。
- **Windows 主会话滚动修复**：在 Pi 全屏等备用屏幕场景补齐丢失的 SGR 鼠标声明，见下文。

## 内存与性能

one2shell 继续使用 Go + MyGo Native UI + Ghostty VT，不引入第二套 UI 框架。

Windows 默认开启「低内存模式」（设置 → 通用，可关闭，重启生效）：

- 使用 MyGo CPU 渲染器，不加载 Direct3D 渲染器。
- 跳过默认装饰壁纸，只保留纯色背景；用户手动选择的背景图仍会显示。
- 图案与主题预览按显示尺寸缩放、延迟加载，输入法检测仅在 IME 开启时解析终端画面。

本机实测单窗口空闲工作集约 **50MB**（最初约 90MB）；同一台机器上仅包含一个文本的 MyGo 空窗口约 **38MB**，这是当前框架的基础开销，Go 堆实际约 5MB。多窗口共享同一进程，随终端标签页和运行任务数量增加会占用更多内存。开启「低内存模式」或关闭自定义背景图可进一步减少占用。

## 快速开始

### 使用发行包

发行版发布在 [GitHub Releases](https://github.com/xmszm/one2shell/releases)，也可以在仓库根目录运行 `go -C app run ./cmd/package` 本地生成两个平台包：

- **Windows x64**：推荐下载安装包 `one2shell-setup-0.1.13-amd64.exe` 按向导安装；安装后可在 Win+R 输入 `one2shell` 或 `o2s` 启动。也可以下载便携版 `one2shell-0.1.13-windows-x64.zip`，完整解压后双击 `one2shell.exe`（不要移走旁边的 `ghostty-vt.dll`）。运行 `demo.cmd` 可直接启动演示（等价于 `one2shell.exe --demo`）。
- **Intel macOS**：下载 `one2shell-0.1.13-amd64.dmg` 打开后拖入 Applications；也可以下载 `one2shell-0.1.13-macos-intel.zip`，解压后打开 `one2shell.app`。命令行演示：`./one2shell.app/Contents/MacOS/one2shell --demo`。

当前为无代码签名版本：Windows 首次运行若出现 SmartScreen 提示，选择「更多信息 → 仍要运行」；macOS 未做 Developer ID 签名及公证，必要时右键打开。

`--demo` 会启动两个监听 `127.0.0.1` 随机端口的本地服务，默认等待 2 秒后显示。点击进程可查看实时日志，点击方形按钮只结束对应分组。

### 从源码运行

需要 Go 1.27.5 或更高版本，在 `app/` 目录执行：

```sh
go run . --demo
```

### 把任务放进侧栏

在应用内的终端运行：

```powershell
# Windows PowerShell
& $env:ONE2SHELL run powershell.exe -NoProfile -Command '1..12 | ForEach-Object { Write-Output $_; Start-Sleep 1 }'
```

```sh
# macOS
"$ONE2SHELL" run /bin/sh -c 'for n in 1 2 3 4 5; do echo "$n"; sleep 1; done'
```

程序会在新 PTY 中为命令提供 `ONE2SHELL`（本程序绝对路径）和私有会话连接信息。支持选择外部 Bash 的工具（如 Pi），可在本次会话中把 `shellPath` 明确设为该绝对路径并使用 `-c` 形式；不要把它设为系统默认 Shell 或全局替换 Bash。Windows 按 Program Files 下的标准 Git Bash 路径寻找 Bash，macOS 使用 `/bin/bash`。

## 界面与快捷键

左上角黑白 S 图标是应用菜单，依次为「新建窗口」「设置」「退出」；设置始终复用同一个独立标签页，终端切到后台仍继续运行。

| 操作 | Windows | macOS |
| --- | --- | --- |
| 设置 | `Ctrl+,` | `⌘,` |
| 新建窗口 | `Ctrl+Shift+N` | `⌘N` |
| 新建标签页 | `Ctrl+Shift+T` | `⌘T` |
| 关闭标签页 | `Ctrl+Shift+W` | `⌘W` |
| 切换进程侧栏 | `Ctrl+Shift+J` | `⌘J` |
| 下一个标签页 | `Ctrl+Tab` | `Ctrl+Tab` |

设置以 JSON 保存在系统用户配置目录的 `one2shell/settings.json`。主题、外观、字体和侧栏选项即时生效；默认目录、Shell、光标形状和闪烁在新建标签页生效。存在托管任务时退出或关闭窗口前默认会确认。

### 0.1.1 · Windows 主会话滚动

Windows ConPTY 有时会丢掉 Pi 全屏启用鼠标跟踪的声明，导致滚轮被当成上下方向键。Windows 主终端会处理这一特定启动序列，只在备用屏幕且缺少鼠标声明时补上 SGR 鼠标模式，返回主屏幕后撤销；不会接管普通 Shell、其他全屏程序、右侧日志或 macOS 的滚轮行为。

- 普通 Shell：输出超过一屏后，在主会话内直接上滚、下滚。
- Pi 全屏模式：直接用滚轮，不要按住 Shift（终端保留选择模式）或 Ctrl（缩放）。

## 工作原理

```
app/                 原生应用：MyGo 窗口/菜单、Ghostty VT 终端、PTY 与任务侧栏
research/            分层验证模块，被 app 直接依赖
```

提交给 `ONE2SHELL run` 的命令由本程序启动在新 PTY 中，输出同时送往主终端和独立只读管道，任务按进程组登记到当前会话。右侧栏读取这些登记与输出，展示运行状态和本机 HTTP 地址中的端口，并只向选中的托管分组发送停止信号。

`research/` 记录了各环节的独立验证：命令执行入口、双路输出、进程组生命周期、任务归属与 Pi 工具链，详见 [research/README.md](research/README.md) 和 [Pi 链路验证](research/04.5-pi-chain/README.md)。

## 兼容性与限制

- 已验证平台：Windows x64 与 Intel macOS 14.1。macOS 最低支持 13.0；尚未覆盖 Apple Silicon 构建。
- 只管理经过 `ONE2SHELL run` 的非交互式命令。主终端可交互；右侧输出是只读管道，不能冒充交互式终端。
- 任务控制端口只接收本地注册和输出事件，不接收远程执行命令，仅适用于可信本机环境。请不要把整个终端环境导出分享。
- 端口来自日志中的本机 HTTP 地址识别，不是系统级归属核查；波形表示输出量，不是 CPU。
- 停止针对托管进程组，普通工具未必响应管道结束，可能被强制终止。关闭会话不会在后台保留任务；尚未覆盖脱离进程组、应用崩溃或第三方工具直接启动的程序。
- 右栏不保留历史；断线后无法确认的记录需要手动移除。
- 尚未验证真实 AI 对话全过程或长时运行；未验证硬件加速性能。

## 开发

应用与 `research/` 两个 Go 模块必须一起保留。在 `app/` 目录运行：

```sh
go test -count=1 ./...
go vet ./...
go run . --demo
go tool mygo build -platform windows/amd64,darwin/amd64 -skip-installer -skip-dmg -skip-notarize -o ../build/native
```

`go tool mygo` 由 `app/go.mod` 中的 `tool` 指令提供。MyGo 会按插件清单校验并打包 Ghostty 原生库；首次构建可能需要联网，也可用 `MYGO_GHOSTTY_VT` 指向匹配的本地库。

- `workspace_test.go` 使用 MyGo 无窗口测试器点击应用菜单、切换主题与进程设置，并检查快捷键和配置保存。
- `scroll_test.go` 中可选的 Pi 滚动回归：将 `ONE2SHELL_TEST_TUI` 设为已安装的 `pi-tui/dist/terminal.js` 的 `file:` URL，执行 `go test -v -run TestScrollPi -count=1`。只运行 Pi 渲染组件，不读取会话内容或调用模型。
- 在 `research/` 可执行 `go test -count=1 ./...`；Node 相关验证见其各子目录 README。
- 显式运行打包程序的 `--smoke` 参数会在当前目录写入 `native-0.png` 到 `native-3.png`，创建测试服务、停止其中一项并检查另一项后退出，请在空临时目录中运行。

## 打包

在项目根目录运行：

```sh
go -C app run ./cmd/package
```

版本号唯一来源是 `app/mygo.json`。脚本读取它，调用 `go tool mygo build` 生成 Windows x64 与 Intel macOS 原生产物，再组装成内容固定的发行包。每次打包都会同步 README 中的版本号与包名，并清空重建 `build/release/`。

需要升级版本时直接运行 `go -C app run ./cmd/package --bump patch`（也可用 `minor`、`major`）：工具会更新 `app/mygo.json`、同步 README 并立即重新打包。也可以先手动修改 `app/mygo.json` 的 `version`，再运行 `go -C app run ./cmd/package`。

- `build/native/`：MyGo 原始构建结果。
- `build/release/one2shell-<版本>-windows-x64.zip`：`one2shell.exe`、`ghostty-vt.dll`、`icon.png`、`demo.cmd`、`.mygo-files`、`README.md`、`NOTICE.txt`。
- `build/release/one2shell-<版本>-macos-intel.zip`：`one2shell.app`、`README.md`、`NOTICE.txt`。
- `build/release/one2shell-setup-<版本>-amd64.exe`：Windows NSIS 安装程序（构建机有 NSIS 时生成）。
- `build/release/one2shell-<版本>-amd64.dmg`：macOS 磁盘映像（在 macOS 上构建时生成）。
- `build/release/SHA256SUMS.txt`：上述发行文件的 SHA-256。

`NOTICE.txt` 由打包工具按二进制实际链接的模块生成。`--skip-build` 复用已有构建结果，`--smoke` 会解压 Windows 包并执行一次 `--smoke` 自检，`--upload` 会连同 MyGo 更新归档、更新清单和 zip 一起上传到对应 tag 的 GitHub 草稿发布。`build/` 不入库。

推送 `v<版本>` 标签会触发 `.github/workflows/release.yml`：校验标签与 `app/mygo.json` 版本一致，通过 `go -C app run ./cmd/package --upload` 上传发行包和自动更新文件，然后发布 GitHub Release。推送前需确保 `CHANGELOG.md` 已写入该版本说明，并配置 `MYGO_UPDATER_PRIVATE_KEY` 仓库机密。

## 仓库结构

```
app/            应用源码：Go 模块、mygo.json、随包资源、品牌素材与打包工具 app/cmd/package
research/       应用依赖的研究模块：Shell 调用、输出流、进程分组、任务登记
spec/           产品定义、架构说明与发布流程
.github/        GitHub Actions 构建与发布工作流
CHANGELOG.md    版本更新日志
AGENTS.md       开发约定
REFLECTIONS.md  开发问题反思记录
LICENSE         MIT 许可证
```

## 许可证与第三方组件

项目自身以 MIT 许可证发布，见 [LICENSE](LICENSE)。

- [MyGo](https://github.com/egoist/mygo)：原生窗口、控件与打包工具（MIT）。
- [Ghostty](https://github.com/ghostty-org/ghostty)：终端内核 `libghostty-vt`（MIT）。
- [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono)：内置字体（SIL OFL 1.1，许可证见 `app/brand/OFL.txt`）。

应用图标源文件为 `app/brand/mark.svg`。
