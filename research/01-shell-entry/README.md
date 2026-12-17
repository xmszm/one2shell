# 01 · 外部 Shell 执行入口

**要回答的问题：** 一个程序原本请 Bash 运行命令。能否让它明确选择一个叫 `one2shell-probe` 的程序，由这个程序启动真正的 Bash，记录开始和结束，同时把执行结果交还给原调用者？

初次结论：**限定范围内可行**。最初验证 Windows Git Bash 的非交互 `-c <一段脚本>` 调用。不是系统级拦截，不替换任何系统文件，也没有配置成日常 Shell。

## 先动手看效果

从项目根目录运行：

```powershell
cd research/01-shell-entry
node verify.mjs
node verify.mjs --pi
```

第一条测试命令只用 Node 做调用者。第二条重跑 Node 测试，再调用本机 Pi 1.10.0 的实际本地 Bash 执行器。不开 AI 会话，不联网请求模型，不加载用户扩展。测试使用 Go 标准库，无第三方 Go 依赖。

- 本机验证环境：Windows x64、Go 1.27.5、Node.js 24.22.2、Git for Windows 2.54.0、Bash 5.3.9。
- 测试默认使用 Windows 的 Git 安装目录下的 `bin/bash.exe`，或其他系统的 `/bin/bash`。可用 `ONE2SHELL_TEST_BASH` 明确指定真实 Bash 的绝对路径。不要将它指向代理本身。
- `--pi` 需要本机 Pi 包。其他安装位置可以通过 `PI_TEST_PACKAGE` 指向含 `dist/core/tools/bash.js` 的包根目录。这个测试引用的是指定版本的实现，升级后需核对。
- 脚本在本目录的临时子目录内编译、记录事件，结束时清理该目录。不修改系统 PATH、Pi 配置或项目外的 Shell 安装。

例如实测中的一行：

```text
PASS pi stderr-exit  started(pid=30568) -> exited(23)
```

为什么退出码 23 也算通过？因为测试故意要求程序向错误通道写入 `failed` 并以 23 退出。代理如果把失败报告成成功，测试反而会失败。PID 是本次启动的 Bash 的进程编号，每次运行通常不同。

## 读图理解

```text
对照：Node / Pi 执行器 ───────────────────────→ Git Bash
实验：Node / Pi 执行器 → one2shell-probe (Go) → Git Bash
                              │
                              └─ 独立测试记录：started、exited、Shell PID、退出码

输入与输出：调用者 ←────── 继承的标准流 ──────→ Git Bash
```

1. [verify.mjs](verify.mjs) 是扮演调用者的实验脚本。Pi 这一组直接使用已安装的 `createLocalBashOperations({ shellPath })`，只在当次调用中指定路径。没有改 Pi 的工具定义。
2. [main.go](main.go) 是被选中的外部程序。它只认识 Bash 的一种调用格式，不知道 Pi、模型或 AI 工具协议。
3. `cmd.Start()` 启动真实 Bash 后，代理马上可以获得它的 PID；`cmd.Wait()` 等它结束，再把退出码还给调用者。
4. 这一步让真实 Bash 直接继承原始输入输出。代理本身**不复制输出**。让终端和调用者同时接收一份输出，是下阶段要验证的另一件事。

## 本机实验记录

| 检查项 | Node 直接调用与代理 | Pi 本地执行器与代理 |
| --- | --- | --- |
| 短命令、中文与引号、含空格工作目录及变量、多行脚本、管道 | 5 项通过 | 5 项通过 |
| 失败信息与退出码 23 | 通过 | 通过 |
| 分开比较 stdout 与 stderr、读取 stdin | 2 项通过 | 不适用：此执行器使用合并输出回调，未提供普通输入流 |
| 12,000 字符载荷 | 直连失败；代理正确输出 12000 | 均正确输出 12000 |
| 实验环境变量不泄漏到脚本 | 通过 | 通过 |

最终代理 **18/18** 组符合预期。每组还验证了两条事件及 PID 一致性。直接对照 **17/18** 组符合预期。脚本对已知的 Git Bash 长参数异常单独输出 `BASELINE`，不把这个失败当作代理应模仿的行为。

### 为什么需要长命令实验？

最初用 Go 原样转交命令参数，16 组中有 2 组失败。再单测 Node 直连 Git Bash，填充 4,096 和 8,000 个字符时成功，8,192 和 12,000 时出现引号未闭合错误。这些是具体样例，不是所有 Windows 程序的统一长度上限。

本机 Pi 的 `dist/utils/shell.js` 对 Windows Git Bash 专门处理了长参数，而指定其他名称的自定义 Shell 时传输方式不同。因此即使 Pi 直连成功，代理到 Git Bash 的第二段也可能出错。实验在 Windows 端改用固定的短启动指令和临时子进程环境变量传递脚本，执行脚本前清除临时变量，不占用 stdin。只用于可信、明确要求执行的测试脚本；这不是安全隔离机制，也不保证任意长度和所有 Bash 边界语义。

### 为什么不能用 PID 当任务编号？

在一次完整测试中，Node 的输入用例和 Pi 的基础用例先后拿到了相同的 Shell PID 28384。操作系统会复用 PID。阶段 04 应单独生成任务 ID，不能按 PID 合并历史记录。

## Intel Mac 实机补测

macOS 14.1 x86_64、Node.js 22.23.5。在 Windows 交叉编译代理后，用 `--prebuilt` 指定产物，在 Mac 上直接运行同一份测试，不需要在 Mac 上安装 Go：

```sh
ONE2SHELL_TEST_BASH=/bin/bash node verify.mjs --prebuilt=./probe
ONE2SHELL_TEST_BASH=/bin/zsh node verify.mjs --prebuilt=./probe
```

系统 Bash 3.2.57 和 Zsh 5.9 各通过 10/10 组。这里仅验证两者共同支持的 `-c` 调用样例；变量名中的 BASH 是早期实验命名。未在 Mac 上测试 Pi 的执行器。

## 还没有证明的事

- 不能由此推论所有 Agent 都会经过该入口；直接启动其他可执行文件的调用不在范围内。
- 统计的是每次 Bash 启动和结束，不是脚本内每条命令，也不代表它的后台服务全部退出。
- 本阶段未验证 PowerShell、CMD、交互式 PTY、Linux、真实 AI 会话、取消与后台清理。异常终止在原型里暂映射为 125。
- 这里没有常驻服务或 GUI。调用 Bash 的逻辑已提取到 [shellcmd/bash.go](shellcmd/bash.go)，与 [阶段 4.5](../04.5-pi-chain/README.md) 共用。
