# one2shell · 原生桌面预览

Go 1.27.5、MyGo Native UI、Ghostty VT。主视图直接连接 PowerShell / 系统 Shell 的 PTY，不含 WebView 或内置 AI。当前是 0.1.1 预览版，非签名发行版。

## 先试用

- Windows：完整解压，双击 `one2shell.exe`。不要移走旁边的 `ghostty-vt.dll`。想直接看到侧栏，运行 `demo.cmd`（相当于 `one2shell.exe --demo`）。
- Intel Mac：解压后打开 `one2shell.app`。命令行演示：`./one2shell.app/Contents/MacOS/one2shell --demo`。未做 Developer ID 签名及公证，系统可能限制运行。
- 演示只启动两个监听 127.0.0.1 随机端口的本地服务。默认等 2 秒再显示，点进程看实时日志，点方形停止按钮只结束对应分组。无任务时侧栏自动隐藏。拖动分隔线可调宽度。

左上角黑白 S 图标是应用菜单：新建窗口、设置、退出。设置始终复用同一个标签，终端切到后台仍运行。Windows 用 Ctrl+, 打开设置，Ctrl+Shift+N / T / W / J 新建窗口、新建标签、关闭标签、切换侧栏；Mac 用 Command+, 和 Command+N / T / W / J。Ctrl+Tab 切换标签。

设置以 JSON 保存在系统用户配置目录下的 `one2shell/settings.json`。外观、主题、字体和侧栏选项即时生效；默认目录、Shell、光标形状和闪烁在新建标签页生效。快捷键页当前仅展示快捷键。菜单「退出」会关闭所有窗口，存在托管任务时默认先询问。

## 哪些进程会显示？

只管理明确经过本程序执行入口的非交互式命令。它不是操作系统任务管理器，不会自动代理任意 Agent 的所有调用。未修改系统工具、PATH、Pi 或其他程序的全局配置。

在应用内部的 PowerShell 运行下面的本机示例，不需要联网：

```powershell
& $env:ONE2SHELL run powershell.exe -NoProfile -Command '1..12 | ForEach-Object { Write-Output $_; Start-Sleep 1 }'
```

macOS 终端示例：

```sh
"$ONE2SHELL" run /bin/sh -c 'for n in 1 2 3 4 5; do echo "$n"; sleep 1; done'
```

程序在新 PTY 中提供 `ONE2SHELL`（本程序绝对路径）和私有会话连接信息。支持选择外部 Bash 的工具可在本次会话中把 `shellPath` 明确设为该绝对路径，使用 `-c` 形式。请勿设置为系统默认 Shell 或全局替换 Bash。此入口只能在本应用的会话中使用；Windows 当前按 Program Files 下的标准 Git Bash 路径寻找 Bash，macOS 使用 /bin/bash。

- 任务控制端口只接收本地注册和输出事件，不接收远程执行命令；仅用于可信本机环境。每个终端标签使用单独的监听器和随机值。不要把整个终端环境导出分享。
- 主终端支持交互；右侧是独立、只读的 Pipe 输出，并不接管输入。识别日志中本机 HTTP 地址展示端口，不是系统级端口归属核查。波形代表输出量，而不是 CPU。
- 停止只针对托管分组，普通工具未必会响应管道结束，可能被强制终止。关闭整个会话不会在后台持久保留任务。尚未覆盖脱离进程组、应用崩溃、第三方工具直接启动的程序或所有 AI 会话。
- 右栏列表仅显示满足时间阈值且未结束的任务，不保留历史；断线而无法确认的记录需手动移除。

## 0.1.1 · Windows 主会话滚动

Windows ConPTY 有时会丢掉 Pi 全屏启用鼠标跟踪的声明，导致滚轮被当成上下方向键。Windows 主终端现在通过 MyGo 的 Conn 接口处理这一特定启动序列，只在备用屏幕且缺少鼠标声明时补上 SGR 鼠标模式；返回主屏幕后撤销。没有强制接管普通 Shell、其他全屏程序、日志侧栏或 macOS 的滚轮行为。依赖 Pi 当前的终端协商序列，未覆盖所有其他 CLI 和自定义协议。

- 普通 Shell：输出超过一屏后将鼠标放在主会话内上滚、下滚。
- Pi 全屏模式：直接用滚轮；不要按住 Shift（终端保留选择模式）或 Ctrl（缩放）。
- 运行可选回归测试时，将 `ONE2SHELL_TEST_TUI` 设为已安装的 `pi-tui/dist/terminal.js` 的 file: URL，执行 `go test -v -run TestScrollPi -count=1`。只启动 Pi 渲染组件，使用 160 行测试文本，不读取会话内容或调用模型。

## 仓库结构

```
app/        应用源码（Go 模块、mygo.json、随包资源）
research/   应用依赖的研究模块：Shell 调用、输出流、进程分组、任务登记
scripts/    发行打包（package.py）、NOTICE 生成（notices.py）与许可证文本
build/      本地构建和 zip 产物（已在 .gitignore 中）
```

`design/` 与 `.impeccable/` 只保留在本地作为设计过程资料，不随仓库发布。

## 开发和复验

项目根目录的 `app/` 和 `research/` 必须一起保留。应用依赖研究模块中的 Shell 调用、输出流、进程分组和任务登记。可在 app 目录运行：

```sh
go test -count=1 ./...
go vet ./...
go run . --demo
go tool mygo build -platform windows/amd64,darwin/amd64 -skip-installer -skip-dmg -skip-notarize -o ../build/native
```

MyGo CLI 会按插件清单校验、打包原生库。开发时可使用 MYGO_GHOSTTY_VT 指向与插件版本匹配的库。首次构建可能需要联网。

## 打包

在项目根目录运行 `python scripts/package.py`。脚本读取 `app/mygo.json` 的版本号，调用 `go tool mygo build` 生成 Windows x64 与 Intel macOS 原生产物，再组装成内容固定的发行包：

- `build/native/`：MyGo 的原始构建结果。
- `build/release/one2shell-<版本>-windows-x64.zip`：`one2shell.exe`、`ghostty-vt.dll`、`icon.png`、`demo.cmd`、`README.md`、`NOTICE.txt`。
- `build/release/one2shell-<版本>-macos-intel.zip`：`one2shell.app`、`README.md`、`NOTICE.txt`。
- `build/release/SHA256SUMS.txt`：两个压缩包的 SHA-256。

`NOTICE.txt` 由 `scripts/notices.py` 根据实际链接进二进制的模块生成。`--skip-build` 复用已有构建结果，`--smoke` 解压 Windows 包并运行一次 `--smoke` 自检。`build/` 不进入 Git。

- `workspace_test.go` 使用 MyGo 无窗口测试器实际点击应用图标、检查三项菜单、切换主题和进程设置，并验证快捷键和配置保存。
- 显式运行打包程序的 `--smoke` 参数会使用默认配置，创建测试服务，在当前目录写入 native-0.png 到 native-3.png，再停止一项并检查另一项，最后自动退出。请在空的临时目录中运行。
- 在 Windows x64 和 Intel macOS 14.1 上运行了菜单测试、打包程序冒烟验证；Vmac 当时没有可用 Metal 设备，使用软件绘制。未验证真实长时 AI 对话或硬件加速性能。

图标源文件为 `app/brand/mark.svg`，参考同级 one2all 的几何黑白轮廓和双眼，改为 S 和独立的光标笔画。内置字体 JetBrains Mono 的许可证位于 `app/brand/OFL.txt`。
