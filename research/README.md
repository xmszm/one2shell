# one2shell 研究记录

目标：验证普通原生终端能否管理用户显式交给它的外部命令。分开验证“谁启动进程”“谁持有输出”“谁能停止任务”，不把某个阶段的结果当成整个产品已可用。

| 阶段 | 要验证的问题 | 验收方式 | 进度 |
| --- | --- | --- | --- |
| [01 命令执行入口](01-shell-entry/README.md) | 不改 Agent 源码，能否从外部执行入口经过一个 Go 代理？ | Node 和 Pi 执行器分别对照直连与代理，检查真实输出、退出码和启动记录 | Windows 18/18；Intel Mac 上 Node + Bash、Zsh 各 10/10（未测 Mac Pi） |
| [02 进程通信](02-process-io/README.md) | 能否让调用者和用户同时看到实时输出？ | 输入前双端收取提示；观察者离开、续读、停止读取；PTY 输入和尺寸变化 | Windows ConPTY 与 Intel Mac POSIX PTY 各 4/4 通过，尚未接 GUI |
| [03 生命周期](03-lifecycle/README.md) | 两个服务能否只停一个？ | 启动器先退出、正常停止、宽限期超时；验证端口回收和另一服务的 PID | Windows 与 Intel Mac 各 10 轮通过（受控子程序） |
| [04 任务归属](04-task-ownership/README.md) | 同名任务会不会停错？ | 两个逻辑终端、重复停止、模拟 PID 重用与停止失败 | Windows 与 Intel Mac 各 10 轮通过（内存登记表） |
| [04.5 Pi 端到端实验](04.5-pi-chain/README.md) | 真实 Bash 工具经外部入口，能否同步观察并独立停止？ | 双服务、独立输出、错归属拒绝、端口回收、继续调用 | Windows Pi 1.10.0 与 Intel Mac Pi 1.7.0 各 4 轮通过；未开 AI 对话 |
| 05 原生终端集成 | 主终端和任务输出能否独立显示？ | MyGo Native UI + Ghostty，验证中文、切换任务、滚动、退出与回收，不用 WebView | [原生预览版](../app/README.md) Windows、Intel Mac 可运行；真实模型对话未验收 |

各阶段共用 `research/go.mod`（Go 1.27+），保留独立实验入口。在 `research/` 中执行 `go test -count=1 ./...` 跑 Go 测试；`node 01-shell-entry/verify.mjs --pi` 验证代理，`node 04.5-pi-chain/verify.mjs` 验证四阶段联动。无需模型 API Key。
