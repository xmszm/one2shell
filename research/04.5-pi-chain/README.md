# one2shell 实验 4.5 · 用真实 Pi Bash 工具跑两项服务

**结论：显式选用外部执行入口时，Pi 能拿到正常输出，另一个进程也能在任务运行期间看到它，并且能只停其中一个服务。** 本实验使用本机安装的 Pi 工具代码，没有启动聊天界面、模型请求、插件或 MCP。它不证明任意 Agent 会自动经过该入口。

## 先运行

在项目根目录执行（Go 1.27+、Node.js、Git Bash 或系统 Bash、已安装 Pi）：

```powershell
cd research/04.5-pi-chain
node verify.mjs
node verify.mjs --reverse
```

默认并发启动，反序用例让 B 先登记再启动 A，确保停止按钮不依赖先后顺序。两条命令都是自动验收，结束会停止 A、B。脚本不修改 Pi 设置、系统 PATH 或 Shell 文件。测试临时程序由脚本编译并清理。

- Windows 默认使用 Pi 1.10.0 和 Git Bash，macOS 默认使用 Pi 1.7.0 和 /bin/bash。版本路径不同，可将 `PI_TEST_PACKAGE` 指向含 `dist/core/tools/bash.js` 的 Pi 包根目录。若需指定真实 Bash，设置 `ONE2SHELL_TEST_BASH` 为绝对路径。
- 没有 Go 的 Intel Mac：在有 Go 的机器上以 `GOOS=darwin GOARCH=amd64 CGO_ENABLED=0` 交叉编译本目录的 `go build -o probe .`。将 probe、verify.mjs、service.cjs 放在 Mac 的同一临时目录，赋予 probe 执行权限后运行 `node verify.mjs --prebuilt=./probe`。
- `go test ./...` 只跑已有 Go 单元和子进程测试。**要测 Pi 整条路径，必须另跑上面的 Node 命令。**

## 谁在调用谁？

```text
verify.mjs：代替模型发起 4 次调用，同时代替用户点击停止
    ├─ Pi 自带的同一个 Bash 工具对象
    │    ├─ 外部入口 A → 分组 A → Bash → Node 服务 A
    │    └─ 外部入口 B → 分组 B → Bash → Node 服务 B
    └─ 观察进程 --panel：登记、接收实时输出、按任务引用发出停止请求
```

在 [verify.mjs](verify.mjs) 里找 `createBashTool(cwd,{shellPath:exe})`。只在创建这个测试对象时指定可执行文件，没替换 Pi 的工具函数。Pi 仍按原流程启动外部程序、处理更新与退出码。

1. [main.go](main.go) 通过[共用转发层](bridge/bridge.go) 作为外部进程接收 `-c`，只接受本实验四种固定输入，不是通用 Shell。启动器等分组就绪再放行，由 [阶段 01](../01-shell-entry/shellcmd/bash.go) 调用真实 Bash。
2. [阶段 02](../02-process-io/journal/journal.go) 先向 Pi 转交原始 stdout/stderr，再把独立副本写入每个任务的有限历史。观察者从自己的游标读取。实验事件用 JSON 传输，原始内容是 Base64 字节，不往 Pi 的输出里插日志。
3. [阶段 03](../03-lifecycle/task.go) 使用 Windows Job Object 或 macOS 进程组。A、B 不响应控制管道结束；本实验等待 100 毫秒后结束选中的分组。130 是代理对明确停止请求的约定，不是服务自然返回的退出码。
4. [panel.go](panel.go) 运行在另一个进程中。每次实验使用独立随机令牌和本机回环连接。任务通过 [阶段 04](../04-task-ownership/registry/registry.go) 的终端、运行实例、任务编号核对。控制入口只接收父进程标准输入传来的停止请求，不在网络上提供执行任意命令的接口。

## 如何证明不是等命令退出后才读日志？

[service.cjs](service.cjs) 在 127.0.0.1 监听随机端口，打印 READY 后继续运行。脚本先要求 Pi 的实时回调和观察进程都收到相同 READY，且两项调用尚未结束，之后才测试停止。连接服务会触发额外 stderr 消息，并返回服务 PID。由此能区分「B 仍是原进程」和「同一端口上另一个服务刚好响应」。

| 检查 | 通过条件 |
| --- | --- |
| A、B 并发 | 两个真实端口、不同 PID 和任务编号；两边在程序退出前都看到对应输出 |
| 错误归属、重复点击 | 错误运行编号被拒绝；停止 A 两次不会停 B |
| 只停 A | Pi 返回 130 且标记错误；A 端口可重新绑定；B 仍返回原 PID，并有新输出 |
| B 运行时继续调用 | C 输出 still-alive 并退出 0；D 从 stderr 输出 expected-error 并退出 23，Pi 正确标错 |
| 结束 | 两个自然退出任务保留 exited 状态；B 停止并释放端口；四项的最终输出与观察结果逐项一致 |

最终版：Windows x64 / Pi 1.10.0 和 Intel macOS 14.1 / Pi 1.7.0 各跑 2 次并发、2 次反序，全部通过。示例：

```text
LIVE B task=2 pid=5404 port=55575 Pi + panel
LIVE A task=3 pid=5407 port=55577 Pi + panel
STOP A Pi exit=130, output matched, port reclaimed
B remains responsive; stale owner rejected and duplicate stop safe
Same Pi tool while B runs: C exit=0, D stderr + exit=23
STOP B Pi exit=130, output matched, port reclaimed
```

## 产品边界

- 这是工具级集成测试。脚本主动并发调用同一工具，**不代表 Pi 聊天会在等待长期前台命令时自动继续下一轮**。没有测真实对话、Pi 主动取消、CLI 异常退出或沙箱。
- 面板是控制进程，不是 MyGo 窗口。当前会话所有者由测试指定，不能从任意外部进程自动还原 AI 的对话 ID。控制进程意外断线会结束受控实验任务，不等于 UI 的隐藏和重连。
- 每项任务只产生少量已知文本，标准流的消息由请求顺序隔开。尚未验证任意二进制、高吞吐、无限日志、中文跨块和两路标准流同时大量写入的端到端行为。代理有短超时与帧限制，不能配置为日常默认 Shell。
