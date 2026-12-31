# Go 距原版 DSH 还有哪些差距

先回答一个容易误判的问题。把原版 SDK 指向 Go，能跑通一次工具调用，能否据此替换整套 DSH？还不能。例如两端都认识 `session/resume`，但它们能否继续一个已经结束的孩子，需要再检查父子关系、历史、名称占用、工作目录和写锁。这里把「入口存在」和「行为已经验证」分开记。

基线为 [DeepSeek Harness 固定提交](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079) 与 `0.2.3-alpha.3` 发行包。优先解决写一个可以操作项目、可以恢复、可以受控协作的 Go Agent 会遇到的问题。[对齐账本](parity.md)按实验展开，[协议](protocol.md)定义课程端支持的输入和限制，[Go 主线](../book/README.md)从零构造。

## 本阶段的取舍

**目标是在 macOS 上用 Go 版 DSH 维护这个仓库。** 从临时副本里的一个失败测试出发，完成定位、审批、修改、独立验收，再中断、重开并解释每一步。项目自己的练习就是第一批任务。下表记录后续工作，已跑过的输入和结果单独记在[对齐账本](parity.md)。最终在隔离副本里让 Agent 修复一个事先选好的真实练习，检查差异只涉及目标文件，独立测试通过，重开后没有重复写入。

- 只验收 macOS。保留已有 Windows、Linux 代码与历史实验，其他操作系统不安排适配、实机测试或发布任务。macOS 上的终端、子进程和沙箱仍要验。Go、课程 TypeScript 和原版 DSH 是三份实现，平台取舍不改变三方对照的要求。
- LSP 和外部连接器各选一个能真实跑通的例子。完成下面的小实验即可，其他语言、厂商和操作不纳入本轮目标。通用 MCP 管理和 OAuth 仍按独立功能推进。
- 其余能力按相同输入下的可见行为对照。读表时把“上游有这个名字”“实际跑过这条路径”“异常时也一样”分开。下方清单仍保留所有原版条目，便于发现差异。

## 开发顺序

P0 先解决可能丢失工作或执行越权操作的问题。P1 让开发者能日常使用。P2 补齐桌面和远程能力。每一项都同时更新 Go 练习、原版对照和失败后的检查方法。编号对应下方原版清单。

| 顺序 | 从什么问题切入 | 下一次交付要拿到的证据 |
| --- | --- | --- |
| P0 ① 执行和恢复 | 子任务结束后父级收不到结果，还能继续改代码吗？ | 先做[父子会话交接](#下一次从这里开始)。接着检查在途工具、超时与取消、重启后的上下文和模型切换、日程重复投递。逐项核对文件内容、调用次数、日志和下一次模型请求。对应 R02–03、R06、M02–07、B01–02、B05、B12、D03。 |
| P0 ② 权限和进程 | 只批准一次写入，下一条命令能否写到项目外？ | 在 macOS 临时工作区里对照拒绝、批准、审批途中撤销与取消。看实际文件、子进程退出、终端释放和作业状态。区分程序策略与系统隔离。对应 R05、M08–11、B03、B06–07。 |
| P1 ① 插件和宿主 | 一个最小扩展从何时起能被模型调用？ | 对照原版 Cordis 的依赖装配、作用域、命令、技能、工作流和卸载。安装前、运行中、重启后各查一次目录，并在更新失败时验证旧工具。对应 M01、B04、B08–09、B13、D05。 |
| P1 ② Web 和日常开发 | 打开工作区后，能否在界面里安全改对一个 Go 函数？ | 从 [ACP 的收据](labs/acp.md) 与 [SDK 交付](labs/sdk-app.md) 接到本机 Web。实际操作选模型、打开项目、流式回答、审批、取消、查看变更与重开，最后用独立 Go 测试验收。补齐 CLI、账号登录、设置与会话查询。对应 B11、D01、D04、A01–02。 |
| P1 ③ 外部工具 | 哪些工具属于当前会话？断开连接后还能调用吗？ | 先核对 MCP 的注册、授权、撤销与资源回收，再做[两项小实验](#两个小实验做到哪里停)。对应 M11、D05。 |
| P2 ① 浏览器与远程操作 | 搜索到网页以后，能否真正操作页面和远程工作区？ | 区分网页检索、浏览器交互、macOS 桌面操作、SSH 与远程接入。分别用受控页面、窗口和工作区核对实际效果、权限和断连。对应 B10、B14、D02、D06。 |
| P2 ② 桌面与交付 | 从 macOS 应用打开、退出再重开，状态和资源是否正确？ | 验证桌面宿主、应用通信、文档与附件、打包和退出清理。追踪用本地接收端核对，避免外发。对应 B14、D04、D06、A02。 |

## 下一次从这里开始

**先观察再决定要不要改。** [第 38 章](../book/38-lease.md)验证的是父会话已经收到通知以后的接管。把退出时刻向前移到子任务已有结束记录、父会话还没有持久化通知的瞬间。当前证据不能回答重启后会发生什么。

1. 在 `go` 目录运行 `go test -count=1 -v ./cmd/dsh -run '^TestRelayRecovery$'`，先复习[已覆盖的交接](../go/cmd/dsh/sdk_handoff_test.go)。用[第 37 章](../book/37-outcome.md)分清“没有开始”和“执行结果未知”。
2. 对读原版 [notifySettlement](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1304-L1346)、[Go finishChild](../go/cmd/dsh/sdk_spawn.go) 和 [TS finishChild](../ts/sdk.ts)。原版释放名额、尝试通知父级，再发布结束事件。父级已不活跃时有提前返回的分支。不能仅凭结束事件推断父级保存了通知。
3. 下一轮在临时项目做三个对照。正常结束、通知落盘前中断、通知落盘后未消费就中断。用可控断点或明确标注的日志截断固定时点，分别记录父子日志、父级下一次输入、实际文件写入次数和等待结果。重开两次看是否重复。先记录原版实际行为，再定共享断言。原版本身的限制与课程主动增加的保护要分别注明。
4. 有差异时先在[共享契约](../tests/contract.mjs)复现，修复后回到第 33–38 章补上读者能复做的反例，更新[三方实验](original-dsh.md#进程退出时的交接)与[对齐账本](parity.md)。若行为相同，保留证据，继续下一处。不要为了章节数重复造题。

## 两个小实验做到哪里停

| 功能 | 最小正例 | 失败对照与完成条件 |
| --- | --- | --- |
| LSP 代码导航 | 在临时 Go 模块里给两种类型各写一个 `Price` 方法。对 `a.Price()` 调用原版 [tool-lsp](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/lsp/tool-lsp/src/index.ts#L183-L213) 的 `goToDefinition`。沿 [requestMethod](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/lsp/lsp-stdio/src/translate.ts#L32-L39) 确认送给真实 `gopls` 子进程的是 `textDocument/definition`。 | 检查返回的文件和定义位置。在调用前同一行加含表情的注释，验证工具从 1 开始的 UTF-16 列号能正确转换。再给无效坐标，确认没有伪造定义。只做 Go 定位。 |
| 外部连接器 | 先照原版[飞书插件的 apply](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/connector/feishu/src/index.ts#L46-L65) 看宿主怎样注册外部 CLI 和技能。课程沿用这个思路，接入本机 Git。让 Agent 用一个只读工具，实查公开的 `golang/go` 仓库里 `go1.25.0` 标签指向的对象。 | 与下方独立命令返回的引用名、对象 ID 比对。停用连接器再请求，工具应当消失，子进程启动计数不再增加。只验注册、真实查询与撤下。没有验证飞书账号、消息发送或全部厂商。 |

独立对照留到开发时执行。只把标签名作为输入，仓库地址固定。宿主在无个人配置的临时环境直接传参数给 Git，测试的模型使用脚本，不把用户代码或会话内容发给第三方。

```sh
git ls-remote --exit-code --refs https://github.com/golang/go.git refs/tags/go1.25.0
```

两项都尚未开发和实测。连接器必须经过实际工具调用和外部服务返回。手工运行命令、缓存结果或回环服务只能作对照。若外部服务不可用，保留未验状态。

## 已有实验从哪里复跑

下面六组用于找已有样例。新工作的优先级以上面的[开发顺序](#开发顺序)为准。

| 主题 | 先预测一次结果 | 已有证据和边界 |
| --- | --- | --- |
| 1　协作 | 把并发名额改为 1，让 `price` 先完成。问它第二次，再只中断它 | 原版、Go 与 TS 各自跑过固定的查、等、发、停场景。交叉打开旧档，身份与消息次序也要成立。从[第 22 章](../book/22-roster.md)动手，复跑[三方实验](original-dsh.md#四个子任务控制工具)。再按[第 114 章](../book/114-depth.md)配置两层任务树，检查同名成员与跨级追问。入口见[控制配置](../examples/control.patch.yml) |
| 2　项目文件 | 两个人读完同一个文件，先保存的人改动会被覆盖吗？补丁第二项失败后怎么恢复？ | 从[第 26 章](../book/26-page.md)搭建，运行[三方对照](original-dsh.md#真实文件的三方对照)。四个文本工具、已读记录和补丁已接入本地 SDK。仍须区分沙箱、远端提供方和平台差异。项目搜索见[第 57 章](../book/57-argv.md) |
| 3　跨进程故障 | 子任务刚接受第二条消息就退出，再让另一个实现接手 | [第 33–38 章](../book/33-relay.md)与[三方交接](original-dsh.md#进程退出时的交接)已经覆盖未开步的整批归还、部分输入、委派权限、写入结果缺失和收到库存通知后的进程竞争。原版批量写入的回执窗口有差别。子档结束到父档入队之间仍没有跨档事务 |
| 4　工具权限 | 同一写操作依次经过工具目录、Hook、用户审批、实际执行、结果处理 | [39–44 章](../book/39-verdict.md)覆盖七个命令检查点。批准一次、写后拦截、检查期间撤销、提示交付和重启已有[三方实验](original-dsh.md#命令检查怎样影响工具和回合)。完整沙箱、其他插件和所有撤权时序还没有覆盖 |
| 5　上下文与会话 | 在重启后读入真实项目说明、切换模型、调工具、压缩、继续 | [第 45–50 章](../book/45-roots.md) 已逐项核对项目说明、下钻、摘要后重建和 9 种互开。[第 51–56 章](../book/51-front.md)接上本地技能。[长结果存储](original-dsh.md#超长结果如何保存和回读)已测分页、图片、清理与互开。还需看模型变化后的工具选择和更多历史修复 |
| 6　装配与宿主 | 用同一段任务启动另一个 profile，换一组工具，再关闭它 | [店铺到收据](labs/tool-activation.md)在单次任务和最小 SDK 核对工具、错误与实际文件。[打印实验](labs/live-tools.md)实测 MCP 同名工具在模型答复前、审批中和发送后被替换。仍缺通用插件装配、任意作用域的根目录替换和完整客户端的资源回收 |

## 清单怎样复核

在仓库根目录运行。第二条要求本地原版 Git 仓库含上述提交，不读工作树里的临时改动。第三条逐字检查教材引用。

```sh
node tests/upstream-surface.mjs --local
npm run compare:surface -- "$DSH_UPSTREAM"
npm run compare:book -- "$DSH_UPSTREAM"
```

[清单校验程序](../tests/upstream-surface.mjs)把下表的名称与协议、两个配置文件的直接条目以及包和应用的一级目录逐项比对。它还检查两端代码中存在 SDK 名称。新增一个名字、漏掉一项、重复归类都会暴露。目录数、配置条目数和方法数是三个不同的单位，无法换算成产品完成率。嵌套配置、条件启用、外部扩展以及每个参数的组合要靠行为实验另验。

**实测**限于本行给出的输入。**部分**表示实现只覆盖部分行为或存在已知差异。**待验**表示尚未取得足以判断的证据。**缺实现**表示课程缺少该原生能力。**支撑**表示开发、打包或测试设施，无须为了得到同样结果重写整套工具链。

## R　协议消息

沿 [types.ts](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/types.ts#L200-L248) 找出方向，再读 [Go 分发](../go/cmd/dsh/sdk.go)、[TS 分发](../ts/sdk.ts)和[官方客户端实验](../tests/sdk-client-parity.mjs)。请求、通知和反向请求分开数。

| 编号 | 原版名称 | 证据 | 现象与边界 |
| --- | --- | --- | --- |
| R01 | `initialize` `shutdown` | 实测 | 官方客户端能初始化、运行和关闭。中止在途 HTTP 请求另有发行包实验 |
| R02 | `session/prompt` `session/query` | 部分 | 文本、图片、命令判定与查询收据已验。只有[四类输入形状](../book/139-queryroute.md)走内建命令分支。任意扩展与宿主配置仍有限制 |
| R03 | `session/resume` `session/wait` | 部分 | V4 和树等待已测。直接用子 ID 恢复应拒绝，在途工作接管另验 |
| R04 | `session/working-directory/get` `session/working-directory/set` | 实测 | 目录切换、无效路径及当前会话归属有三端用例，范围见 [SDK 实验](labs/sdk-parity.md) |
| R05 | `user-question/ask` `approval/request` `user-question.cancelled` | 部分 | 验过提问和单次批准。超时后图形界面接答、全部 Hook 还有差距 |
| R06 | `session.event` `session.status` `session.query.completed` | 部分 | 能记录回合与命令完成，事件的所有变体并未逐项核对 |
| R07 | `subagent.started` `subagent.finished` | 实测 | [第 21 章](../book/21-tree.md)校验父子订阅、结束原因和交付，远程执行另计 |

两端另开的 `session/fork` 属于[课程控制器](../go/cmd/dsh/sdk_controller_fork.go)。[宿主命令和反馈](protocol.md#宿主命令入口)也通过该控制器演示。原版的分支能力有其他调用入口。不要把课程扩展列成这版 SDK 的原生请求。

## M　最小 SDK 的直接配置

核对 [sdk-minimal 配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml)。原版通过服务装配功能，Go 的入口主要在 [sdkRuntime](../go/cmd/dsh/sdk.go) 和 [sdkSession](../go/cmd/dsh/sdk_session.go)，表里映射的是它们承担的行为。

| 编号 | 直接条目 | 证据 | 现象与边界 |
| --- | --- | --- | --- |
| M01 | `sdk-app-startup` `sdk-jsonrpc-server` | 部分 | 最小 SDK 行协议及[有顺序的补丁层](../book/258-patchorder.md)已有对照。编辑器读取显式传入的层，未提供通用 Cordis 启动与任意插件装配。 |
| M02 | `llm` `llm-deepseek` `deepseek-llm-api-extensions` `deepseek-auth` `llm-retry` | 部分 | Messages、图片、重试、[授权](original-dsh.md#模型凭据与授权流程)、[账号模型目录](original-dsh.md#由目录选择到账号推理)、[官方目录与请求默认值](original-dsh.md#官方目录与有效请求)均有三方证据。完整部署参数、运行中替换和全部跨路线重放组合仍需验证。 |
| M03 | `session` `sessions` `session-projection` `session-checkpoint-policy` | 部分 | V4 普通和压缩日志、锁、分支和部分迁移见[存储](../go/cmd/dsh/sdk_native_timeline.go)。[检查点](../book/193-rowstamp.md)覆盖 14 个原生单元的落盘与重建，保留完整日志校验。默认路径、全部旧档与运行中动态注册仍有差距。 |
| M04 | `session-title` `session-log-deepseek` `plugin-package-inventory-deepseek` | 部分 | [会话标题](../book/106-firstprompt.md)和[日志、插件清单](original-dsh.md#普通模型请求的两个附加字段)均有三端实测。课程要求宿主分别允许接收源，清单只列接口名，不读取本地 npm 包版本。尚未覆盖动态插件、所有嵌套会话和外部账户 |
| M05 | `system-prompt` `working-directory` `attachment-local` | 部分 | 验过提示投影、目录变更和图片。任意插件注入与附件类型仍有限制 |
| M06 | `token-meter` `compaction-basic` `image-offload` | 部分 | 压力、用量、手动和自动压缩有实验。跨会话统计、全部模型计价待补 |
| M07 | `agent` `agent-loop` `tools` `tool-registry-native` | 部分 | [循环](../go/harness/runtime.go)、[两层注册表](../book/152-ptcroot.md)、并行与排空已实现。仍缺所有工具提供方的动态注册、完整 Hook 与重入组合。 |
| M08 | `filesystem` `tool-fs` | 部分 | SDK 最小配置的文件工具仍只开放图片。显式开启 [read、write、edit、apply_patch](protocol.md#sdk-项目文件工具) 后可操作当前目录。三方核对了冲突、补丁、元数据和重启。路径别名与远端故障未完全覆盖。Windows 不列入验收 |
| M09 | `sandbox` `sandbox-policy` `subprocess` `pty` `terminal-bash` `persistent-bash` | 部分 | 本机 PTY 和受限权限路径已测。macOS 系统隔离、进程树退出与资源回收仍需验证 |
| M10 | `terminal-pwsh` `persistent-pwsh` | 部分 | [第 131–136 章](../book/131-shellscope.md)在 macOS 以真实 PowerShell 7 通过原版、Go 和 TS 对照。已实现 Go ConPTY 与 TS 的 Windows 终端分支。Windows 原生交互和 Linux 输入探测未实测，均不列入当前计划 |
| M11 | `timer` `jobs` `mcp-resources` | 部分 | [命令作业](../book/81-jobslot.md)、[工作流](../book/176-flowjob.md)和[输出观察](../book/178-watchoffset.md)覆盖两条读取路径、独立订阅、取消与退出。[计时器](../book/88-ticks.md)与 [MCP 资源](../book/91-mcpcursor.md)分别核对。仍有多层资源和第三方作业来源适配待验。 |

## B　基础配置额外装配的条目

对 [base 配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/base/cordis.patch.yml) 的直接条目按名称与 M 表求差集。基础配置和最小配置是两套组合。名字相同的插件也可能参数不同，`tool-fs` 就是例子。

| 编号 | 原版名称 | 证据 | 优先核对的行为 |
| --- | --- | --- | --- |
| B01 | `subagent` `subagent-spawn-in-process` `tool-subagent` `tool-subagent-control` `session-query-sqlite` | 部分 | [多层委派](../book/114-depth.md)、[查询](../book/120-twosources.md)与[归档](../book/149-exporttree.md)已验。含查询器读取 SDK 写档的 18 个组合和三种 SDK 写档与三种归档器的 9 个组合。仍缺全部匿名旧成员、通用旧档查询和外部执行。 |
| B02 | `subagent-fork-in-process` `tool-subagent-fork` `agent-team` `tool-agent-team` | 部分 | [在线分支](../book/24-followup.md)、[共享任务板](../book/75-teamflag.md)与[跨级接管](original-dsh.md#从子任务派出下一层)已验，包括继承父身份、跨级认领与重开。仍缺宿主动态开关和追加后刷盘失败的等价可见性。 |
| B03 | `approval` `permission` `user-questions` `bash-sandbox` | 部分 | 单次审批、权限预设、提问和部分沙箱选项可用。[子任务委派](../book/36-worker.md)已验两种自定义预设与全权限预设，仍缺自动审批集成和全部策略组合 |
| B04 | `commands` `command-compact` `goal` `command-goal` `goal-round-driver` `tool-goal` `plan-mode` | 部分 | [第 137–142 章](../book/137-slashline.md)已验原始命令、SDK 路由、参数、附件、命令回执和计划输入。内建目录支持进程内局部覆盖，宿主控制器有单独接口。任意第三方处理器、暂存文件收据和图形客户端尚未全验 |
| B05 | `timeout-policy` `tool-result-pruner` `spill-local` `spill-policy` `repeat-tool-reminder` | 部分 | [长结果](../book/63-locator.md)、[连续调用提醒](../book/73-streak.md)与[超时策略](../book/87-toolclock.md)均已接入。已对照搜索工具的执行截止时间。外部扩展和嵌套策略的全部组合尚未验证 |
| B06 | `tool-bash` `tool-pwsh` `pwsh-sandbox` `shell-env` `tool-jobs` | 部分 | [独立 Bash 与作业控制](original-dsh.md#一条命令只有一次启动)和[独立 PowerShell](original-dsh.md#同一单价与两个进程)均有三端证据。尚未复刻完整登录环境捕获、并装多方言工具，以及 macOS 上的完整进程治理 |
| B07 | `tool-fs-search` `fs-sandbox` `fs-observation-policy` | 部分 | [已读记录与过期保护](../book/29-observe.md)已经通过同路径并发、跨会话、换目录和进程重启实验。[本地项目搜索](original-dsh.md#找出总价函数)已测两类模式、卡片、重启、盲写与真实模型。仍缺完整隔离与远端后端 |
| B08 | `agent-instructions` `skill` `skill-filesystem` `tool-skill` `upstream-skills` | 部分 | [项目说明](original-dsh.md#项目说明怎样进入下一步)已验发现、去重、渲染和更新。[本地技能](original-dsh.md#技能目录和正文何时进入请求)已验发现、按需读取、改名、目录更新、压缩和交接。尚缺动态作用层、系统文件监听与上游技能提供方 |
| B09 | `ptc-runtime` `tool-registry-ptc` `workflow-ptc` `tool-workflow` `tool-todo` | 部分 | [清单](original-dsh.md#一张清单和两种提醒)、[程序化调用](../book/152-ptcroot.md)与[工作流](../book/164-flowinput.md)都有原版对照。工作流覆盖实际子会话、结构化返回、流水线、后台与嵌套提交。仍缺完整 Node 运行环境、宿主文件策略与所有提供方组合。 |
| B10 | `web` `web-search-deepseek` `web-deepseek-api` `web-fetch-http` `tool-web` | 部分 | [第 98–105 章](../book/98-webroute.md)与[三端实测](original-dsh.md#网页搜索与抓取的三方对照)覆盖 HTTP、两种搜索协议、专用抓取、限流与来源。宿主额外授权访问站点。账号授权、任意网页排版与真实搜索服务费用链路未验证 |
| B11 | `llm-deepseek-account` `deepseek-account` `cli-account` `llm-pi-ai` `credentials` `authorization` `agent-default-model` | 部分 | [授权](../book/205-slotname.md)、[登录](../book/215-serviceorigin.md)、[账户推理](../book/231-listingpath.md)、[API 模型表](../book/249-catalogentry.md)和[持久化默认选择](../book/268-savedefault.md)已实现。CLI、Pi 和完整宿主登录仍待接入。 |
| B12 | `session-persistence-jsonl` `session-projection-cache` `storage` `storage-json` `storage-domain` `session-title-llm` | 部分 | [标题](original-dsh.md#同一条提问怎样产生两种标题)、[导出](../book/148-rawprefix.md)、[存储](../book/184-storename.md)与[投影缓存](original-dsh.md#检查点与原版互开)有实测。缓存含 9 种交接和原版写档后 6 种重建，课程 SDK 未用缓存代替完整日志校验。旧域 3–6 的全部历史数据、动态单元与 SQLite 后端仍待验。 |
| B13 | `config-editor` `settings` `agent-preset-registry` `command-feedback` `plugin-manager` `tool-plugin-manager` `hmr` | 部分 | [会话反馈](../book/141-feedback.md)、[配置编辑](../book/258-patchorder.md)、[在线设置](../book/276-livefields.md)、[预设](../book/290-presetshape.md)、[模型工具](../book/350-checkaccess.md)、[插件安装](../book/338-lookupanswer.md)、[插件配置与宿主](../book/322-bundlecatalog.md)和[插件来源与构建授权](../book/306-pluginmention.md)有原版组件与课程双端实验。当前已验证提及、软件源、版本候选、替换条件、策略文件、启停保护、精确授权与跨端恢复。本机安装、卸载、重试、取消和版本检查有组件对照，模型工具验证单次审批、分页、条目和包开关、离线安装、移除和豁免。[热更新](../book/356-stocklive.md)有原版组件、Go 与 TS 的文件监听、模块归属、配置重组与源码回退实验，两端 SDK 跨会话切换工具。通用 Cordis 扩展、完整 Node 加载缓存、多层宿主监听与外部 Git 传输仍有差异。 |
| B14 | `otel` `session-telemetry-otel` `typert` `typert-gateway` `typert-loader` `remote-access` | 缺实现 | 宿主通信、追踪和远程接入没有完整实现，测试不外发遥测 |

## D 和 A　继续向外看

这一层防止只看 SDK 就漏掉其他入口。同一行的目录提供相关代码位置，详细程度以 M、B 表和行为实验为准。

| 编号 | [packages](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages) 和 [apps](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/apps) 目录 | 证据 | 读者接下来可以追问什么 |
| --- | --- | --- | --- |
| D01 | `core` `llm` `context` `guard` `compaction` `session` `session-query` `sdk` | 部分 | 对话、重试、恢复、压缩与 SDK 入口先按 M 表查证 |
| D02 | `fs` `workspace` `storage` `attachment` `shell` `terminal` `subprocess` `sandbox` `spill` | 部分 | 当前项目如何确定，远程工作区和附件如何隔离 |
| D03 | `subagent` `team` `jobs` `interaction` `plan` `goal` `todo` `workflow` `schedule` | 部分 | [团队](../book/75-teamflag.md)与[子任务](../book/114-depth.md)、[作业](../book/81-jobslot.md)、[命令](../book/137-slashline.md)和[工作流](../book/164-flowinput.md)均有实测。[日程](labs/sdk-app.md#6到期提醒怎样进入会话)已验证七类记录、旧表读取、收件箱投递与回执。跨主机、自动创建目的会话和后台作业重建另验。 |
| D04 | `api` `account` `credentials` `identity` `settings` `telemetry` `feedback` | 部分 | [账号生命周期](../book/215-serviceorigin.md)、凭据引用与反馈导出有实验。未使用个人账号、真实登录网站或线下身份。宿主偏好、遥测和完整应用装配待核对。 |
| D05 | `bundle` `preset` `boot` `host` `extensions` `ptc-runtime` `skill` `mcp` `connector` `lsp` | 部分 | [MCP](../book/90-rpcpair.md)有标准流、HTTP 和按需加载，[程序运行时](../book/162-ptcstop.md)提供隔离执行和工具绑定。MCP 管理、OAuth、宿主与市场仍待补。连接器和语言服务按[两个小实验](#两个小实验做到哪里停)验收。 |
| D06 | `client` `acp` `typert` `ssh` `web` `browser-use` `computer-use` `shared-texture` `document` `deliverables` | 部分 | [第 143–151 章](../book/143-viewblocks.md)完成 Web 会话只读下载的两个路由和本机命令。[编辑器协议](labs/acp.md)、[交付与 Office](labs/sdk-app.md)已有客户端和实际文件实验。完整 Web、桌面宿主、浏览器与远程操作仍有缺口。 |
| D07 | `experimental` `test-support` `util` | 支撑 | 研究性组件、测试支持和工具库按具体需求对照 |
| A01 | `cli` | 部分 | [单次任务](../book/372-oneshot.md)、最小 SDK、编辑器 ACP 与 SDK 应用可运行。[390–405 章](../book/390-argprefix.md)核对五套配置的选择、替换、YAML 和 Schema。[406–417 章](../book/406-plugintail.md)核对插件管理、精确授权、本地离线安装、依赖拒绝与恢复。[418–425 章](../book/418-appshape.md)将受控的包层接入运行中的工具和归档，核对卸载后的工具恢复。仍缺任意第三方声明收集、通用 Cordis 装配、完整交互终端和真实包源验证。保留[宿主环境差异](original-dsh.md#管理插件时究竟改了哪一层) |
| A02 | `desktop` `desktop-host` `web` | 缺实现 | 本仓库的本机阅读器用于学 Go。原版客户端应用尚未实现 |
| A03 | `desktop-publisher` `plugin-market-generator` | 支撑 | 构建与分发工具单独评估，不计入执行循环的验证 |

复查一行时，先找到原版实际打开该功能的配置，再找执行符号、输入、持久化和退出路径。能跑发行版时用同一份夹具对照三端。只有静态阅读的格子继续标为待验。
