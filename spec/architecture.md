# one2shell 架构说明

## 目标与边界

one2shell 是一个原生桌面终端。左侧是普通终端会话，右侧是当前会话内由本程序显式托管的长期任务。它不内嵌 AI，不重画 CLI 界面，不做系统任务管理器。

- 平台：Windows x64 与 Intel macOS（最低 macOS 13.0），各自保留窗口习惯。
- 技术栈：Go 1.27.5、MyGo Native UI、Ghostty VT，不使用 WebView。
- 命令只能通过 `ONE2SHELL run ...` 显式进入托管；不修改系统工具、PATH、Shell 或 Agent 的全局配置。

## 仓库目录

```text
one2shell/
├── README.md                  项目介绍、使用、开发与打包说明
├── AGENTS.md                  协作与代码约定
├── REFLECTIONS.md             开发问题反思记录
├── LICENSE                    MIT 许可证
├── .github/workflows/         CI 测试、打包与产物上传
├── spec/
│   ├── product.md             产品定义与约束
│   ├── architecture.md        本文件
│   └── releasing.md           发行流程
├── app/                       应用源码（Go 模块 one2shell）
│   ├── main.go                入口、窗口、--demo / --smoke / run 子命令
│   ├── workspace.go           多窗口、标签页、菜单、快捷键、关闭确认
│   ├── session.go             会话 tab、托管任务 job、侧栏数据、本地监听器
│   ├── preferences.go         设置界面与 settings.json 持久化
│   ├── theme.go               主题与嵌入资源
│   ├── mainterm_windows.go    Windows 终端创建与滚动补丁
│   ├── mainterm_other.go      非 Windows 终端创建
│   ├── mousemode.go           鼠标模式序列处理
│   ├── scroll_test.go         可选 Pi 滚动回归
│   ├── workspace_test.go      无窗口界面与设置测试
│   ├── mygo.json              应用名、版本、标识符、macOS 最低版本
│   ├── go.mod / go.sum
│   ├── resources/             随包资源：icon.png、windows/demo.cmd
│   ├── cmd/package/           发行打包工具：构建、zip、NOTICE、SHA256SUMS
│   └── brand/                 LOGO、字体、主题预览、OFL
├── research/                  研究验证模块（Go 模块 one2shell/research）
│   ├── 01-shell-entry/        命令执行入口代理
│   ├── 02-process-io/         PTY 双路输出与 journal
│   ├── 03-lifecycle/          进程组生命周期与停止
│   ├── 04-task-ownership/     任务登记与归属校验
│   └── 04.5-pi-chain/         端到端桥接实验
└── build/                     本地生成，不进入仓库
    ├── native/                MyGo 原始构建结果
    └── release/               发行 zip 与 SHA256SUMS.txt
```

## 运行架构

```mermaid
flowchart LR
    subgraph OS["操作系统"]
        SH["PowerShell / Shell<br/>PTY"]
        GATE["子进程 one2shell --gate<br/>受控命令组"]
        CMD["实际任务进程"]
    end

    subgraph APP["one2shell 主进程"]
        subgraph UI["MyGo Native UI"]
            WIN["workspace 窗口<br/>标签栏 + 菜单 + 设置页"]
            TERM["主终端 terminal.Terminal<br/>Ghostty VT"]
            PANEL["右侧进程面板<br/>任务列表 / 输出详情"]
        end

        subgraph SESSION["每个标签页独立会话 tab"]
            LISTEN["127.0.0.1 随机端口监听<br/>+ 32 字节随机 token"]
            REG["registry 任务登记<br/>终端 / 运行实例 / 任务引用"]
            JOBS["jobs / detail 状态<br/>耗时、端口、输出波形"]
        end

        ENTRY["one2shell run 入口"]
    end

    SH -->|"输入 $ONE2SHELL run ..."| ENTRY
    ENTRY -->|"Hello(token,label,PID)"| LISTEN
    ENTRY -->|"门控启动"| GATE
    GATE --> CMD
    CMD -->|"stdout/stderr"| JOURNAL["journal 双路分发"]
    JOURNAL -->|"原始输出"| SH
    JOURNAL -->|"Frame 事件流"| LISTEN
    LISTEN -->|"校验 token，登记任务"| REG
    REG --> JOBS
    JOBS --> PANEL
    SH <-->|"PTY 读写"| TERM
    PANEL -->|"仅停止字节"| ENTRY
    ENTRY -->|"结束进程组"| CMD
```

## 一次托管任务的流程

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户
    participant T as 主终端 / Shell
    participant R as one2shell run 代理
    participant G as --gate 子进程
    participant J as journal
    participant L as 标签本地监听器
    participant P as 右侧进程面板

    U->>T: 输入 $ONE2SHELL run dev
    T->>R: 启动 run 子命令
    R->>L: 连接 127.0.0.1:随机端口，发送 Hello(token,label,PID)
    L-->>R: 校验 token，登记任务
    R->>G: 等待门控字节后启动受控命令
    G-->>T: 输出透传到主终端
    G->>J: 写入 stdout/stderr 分块
    J->>L: 按 Frame 推送独立副本
    L->>P: 更新任务列表、输出、端口、波形
    U->>P: 查看任务输出 / 停止
    P->>R: 发送停止字节
    R->>G: 结束该任务进程组
    G-->>P: 任务结束，从列表移除
```

## 模块依赖

```mermaid
flowchart TD
    APP["app 原生桌面应用"]
    MYGO["MyGo Native UI + 打包 CLI"]
    VT["Ghostty VT 终端内核"]
    R1["research/01-shell-entry<br/>shellcmd 执行入口"]
    R45["research/04.5-pi-chain<br/>bridge 通信桥"]
    R4["research/04-task-ownership<br/>registry 任务归属"]
    R2["research/02-process-io<br/>journal 双路输出"]
    R3["research/03-lifecycle<br/>进程组生命周期"]
    PACK["app/cmd/package"]

    APP --> MYGO
    APP --> VT
    APP --> R1
    APP --> R45
    APP --> R4
    R45 --> R2
    R45 --> R3
    PACK --> MYGO
```

`app/go.mod` 通过 `replace one2shell/research => ../research` 直接引用研究模块，因此两个目录必须一起保留。`app/go.mod` 的 `tool` 指令提供 `go tool mygo`。

## 关键约束

- **显式入口**：只有 `one2shell run <program> [args...]` 能创建托管任务；`--gate` 通过标准输入的门控字节确认后启动目标命令，避免在注册前就执行。
- **会话隔离**：每个标签页独立监听 `127.0.0.1:0`、独立 token、独立 registry owner；侧栏只显示当前标签页的任务。
- **只读观察**：任务输出经 journal 复制一份发往面板，控制连接只接收用户停止字节，不接收任意命令。
- **任务归属**：停止操作必须携带「终端、运行实例、任务」引用，由 registry 校验；名称、端口、PID 只用于显示。
- **生命周期**：停止针对受控进程组；任务确认结束后从列表移除，不保留历史；关闭会话不后台保留任务。
- **界面**：单栏布局，不新增第三栏、底部状态栏或面板；右栏无任务默认隐藏，可固定或收起，设置复用独立标签页。界面继续使用 MyGo Native UI（不引入第二套 UI 框架）；Windows 默认开启低内存模式（CPU 渲染、跳过默认装饰壁纸），可通过设置关闭并重启恢复 GPU 渲染与壁纸。
- **主窗口分层**：根容器按层级堆叠：Layer 0 为常驻背景层（纯色背景/壁纸，跨标签页与设置页保持不重建），Layer 1 为主窗口内容层（标题栏、标签内容或设置页），Layer 2 为侧栏浮层（绝对定位、ZIndex 10，仅覆盖标题栏以下区域），Layer 3 为模态浮层（更新弹窗，绝对定位、ZIndex 100）。侧栏动画期间覆盖终端滑动，动画稳定后由内容层占位一次，避免终端逐帧重排。
- **平台差异**：Windows 通过 MyGo Conn 接口处理备用屏幕滚轮鼠标声明补丁（`mainterm_windows.go`、`mousemode.go`），非 Windows 保留系统默认行为。
