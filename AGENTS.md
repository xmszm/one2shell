# one2shell 开发约定

先读 [spec/product.md](spec/product.md) 与 [spec/architecture.md](spec/architecture.md)，再改代码。产品约束和架构边界比实现细节优先。

## 项目结构

- `app/`：主应用（Go 模块 `one2shell`），包含 MyGo Native UI、Ghostty VT 终端、PTY 与任务侧栏。
- `research/`：独立验证模块（Go 模块 `one2shell/research`），app 通过 `replace` 直接依赖其中的执行入口、bridge、journal、生命周期和 registry 代码。两个目录必须一起保留。
- `app/cmd/package/`：Go 编写的发行打包工具（只依赖标准库），调用 MyGo 构建并组装 zip、生成 NOTICE 与校验和。
- `build/`：本地构建与发布产物，已忽略，不要提交。
- `spec/`：产品定义与架构说明，功能变更时同步更新。

## 环境与命令

- Go 1.27.5 或更高版本，Windows x64 与 Intel macOS 为当前目标平台。
- 在 `app/` 目录执行常规开发命令：

```sh
go test -count=1 ./...
go vet ./...
go tool mygo vet .
go run . --demo
go tool mygo build -platform windows/amd64,darwin/amd64 -skip-installer -skip-dmg -skip-notarize -o ../build/native
```

- `go tool mygo` 由 `app/go.mod` 的 `tool` 指令提供，不要改回带版本号的 `go run ...@version`。
- `research/` 中执行 `go test -count=1 ./...`。
- 打包在仓库根目录执行 `go -C app run ./cmd/package`，自检加 `--smoke`（解压 Windows 包后运行 `--smoke`，需要 GUI 环境）。
- `--smoke` 和 `--sample` 等入口只用于显式自检/演示，不要把它们接入正常用户流程。`--smoke` 会在当前目录写入 `native-0.png` 到 `native-3.png`，请在空临时目录运行。

## MyGo 用法

- 不要凭印象写 MyGo API。版本以 `app/go.mod` 为准（当前 `v1.0.0-beta.14`）；用 `go list -m -f '{{.Dir}}' github.com/egoist/mygo` 找到模块目录，查其 `docs/`、`docs-zh/` 和 `go doc github.com/egoist/mygo/...`。
- 使用 retained API：视图只构建一次，状态用 `ui.NewSignal`，结构变化用 `ui.Show` / `ui.For` / `ui.Dynamic`，样式用 `style` 包。不要用每帧重建的旧 API。
- 不要在视图函数体、Effect 或 goroutine 中写 signal；后台结果通过 `win.Update` 回到主线程。
- 改完运行 `go tool mygo vet .` 与 `go test -count=1 ./...`。

## 架构与安全边界

- **只有显式入口能创建任务**：`one2shell run <program> [args...]` → `--gate` → 受控命令。不要增加自动代理数量、系统级 hook 或拦截任意子进程的逻辑。
- 每个标签页使用独立本地监听器（`127.0.0.1:0`）和随机 token；不要跨标签复用监听器或 token，不要把 token/环境导出到日志、界面或包中。
- 控制连接只允许发送停止字节与注册/输出事件，**永远不要通过监听端口执行命令**。主终端的输出是只读管道副本，不要试图把它变成交互式输入通道。
- 任务归属以 registry 中的「终端、运行实例、任务」引用为准；不要用名称、PID 或端口作为停止依据。
- 停止只作用于受控进程组；不要在关闭会话后后台保留任务，也不要引入任务历史列表。
- 不修改系统默认 Shell、PATH、Pi 或 Agent 的全局配置；入口信息只在当前会话环境中提供。
- UI 约束以 `spec/product.md` 为准：不内嵌 AI、不重画 CLI 对话、不加第三栏或底部状态栏、无任务时右栏自动隐藏、设置复用独立标签页。
- Windows 特有问题只做范围明确的最小补丁（见 `app/mainterm_windows.go`、`app/mousemode.go`），不要接管普通 Shell 或 macOS 的滚轮行为。
- 下载加速（`app/update_accel.go`）只允许更新归档（`.tar.gz`/`.delta`）在直连下载失败时回退到 `gh-proxy.com` 镜像；更新清单、GitHub API 和其他请求不得走镜像，清单与归档始终由内置 Ed25519 公钥验签。

## 测试

- `workspace_test.go` 使用 MyGo 无窗口测试器测试菜单、主题、进程设置、快捷键与设置保存；改动 UI 交互后保持通过。
- 滚动回归可选运行：`ONE2SHELL_TEST_TUI=<pi-tui/dist/terminal.js 的 file: URL> go test -v -run TestScrollPi -count=1`，不得读取真实会话内容或调用模型。
- 修改生命周期、进程归属、双路输出或 Pi 桥接时，同时更新并验证 `research/` 下对应模块的测试与说明。
- 不要声称已验证未实际运行的平台（例如 Apple Silicon、Windows ARM、真实长时 AI 对话）。

## 打包与发布

- 发行包只通过 `go -C app run ./cmd/package` 生成；不要手工复制文件到 `build/` 或手工压缩。
- 版本号唯一来源是 `app/mygo.json` 的 `version`。升版本使用 `go -C app run ./cmd/package --bump patch|minor|major`，或在修改 `version` 后运行 `go -C app run ./cmd/package`；脚本会同步 README 版本引用、检查/插入 `CHANGELOG.md` 章节并重建 `build/release/`。不要手工改 README 里的版本号或 zip 文件名。
- 推送 `v<版本>` 标签会触发 `.github/workflows/release.yml`：校验标签与 `version` 一致，使用仓库机密 `MYGO_UPDATER_PRIVATE_KEY` 运行 `go -C app run ./cmd/package --upload` 上传更新归档、清单和 zip，然后发布 GitHub Release。更新签名私钥不能提交进仓库；公钥在 `app/mygo.json` 的 `updates.publicKey`，发布后不要随意更换。
- 包内容固定：
  - Windows 便携 zip：`one2shell.exe`、`ghostty-vt.dll`、`icon.png`、`demo.cmd`、`.mygo-files`、`README.md`、`NOTICE.txt`
  - macOS 便携 zip：`one2shell.app`、`README.md`、`NOTICE.txt`
  - Windows 安装包：`one2shell-setup-<版本>-amd64.exe`（NSIS，构建机有 NSIS 时生成）
  - macOS 磁盘映像：`one2shell-<版本>-amd64.dmg`（在 macOS 上构建时生成）
  - 同时生成 `SHA256SUMS.txt`（覆盖所有发行文件）
- `NOTICE.txt` 由 `app/cmd/package` 按二进制实际链接模块生成，不要手工编辑或提交生成结果。
- 随包 README 由 `app/cmd/package` 从根 `README.md` 生成（会去掉依赖仓库 logo 的头部）。新增随包资源时同步更新打包工具的校验与文档。
- `.github/workflows/build.yml` 负责 CI 测试、打包并上传 `build/release/` 产物；`release.yml` 负责 tag 发布与自动更新文件上传。发行流程见 `spec/releasing.md`。
- 不要提交构建产物、zip、测试截图、日志、本地设计目录或任何密钥。

## Git 与文档

- 默认分支为 `master`，提交信息简洁说明改动目的。
- README 面向使用者，只描述仓库实际包含或脚本实际生成的内容；不要暴露未入库的本地目录或中间产物。
- 品牌名固定为 `one2shell`，全小写；界面、窗口和应用标识保持一致。
- 修改用户可见行为、架构边界或目录结构时，同步更新 `README.md`、`spec/` 和本文件的相关部分。

## 问题反思记录

- `REFLECTIONS.md` 只记录生成或修改代码/产物时，所使用的东西（API、命令、依赖、格式、模板、资源路径等）导致产品构建、运行或发行包报错/失效的问题；不记普通功能缺陷或风格调整。
- 每次出现这类问题先记录到 `REFLECTIONS.md`：生成时用了什么、导致什么产品错误、正确做法、次数。
- 同类问题合并计数；**累计达到 3 次时，必须把结论写成规则加入本文件，并在 `REFLECTIONS.md` 标记「已入规则」**。
- 修改相关代码或文档前，先看一眼 `REFLECTIONS.md` 里次数较高的问题，避免重复犯错。
