# Go 距原版 DSH 还有哪些差距

先回答一个容易误判的问题。把原版 SDK 指向 Go，能跑通一次工具调用，能否据此替换整套 DSH？还不能。例如两端都认识 `session/resume`，但它们能否继续一个已经结束的孩子，需要再检查父子关系、历史、名称占用、工作目录和写锁。这里把「入口存在」和「行为已经验证」分开记。

基线为 [DeepSeek Harness 固定提交](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079) 与 `0.2.3-alpha.3` 发行包。优先解决写一个可以操作项目、可以恢复、可以受控协作的 Go Agent 会遇到的问题。[对齐账本](parity.md)按实验展开，[协议](protocol.md)定义课程端支持的输入和限制，[Go 主线](../book/README.md)从零构造。

## 本阶段的取舍

**这轮的目标是在 macOS 上，用 Go 版 Agent 修好本仓库的一道练习。** 先在隔离副本里跑出一个失败，让 Agent 找到原因、申请一次修改、写完再由宿主程序独立验收。中途可以拒绝、取消或重开。读者要能指出哪一步改了文件、谁批准的、重开后凭什么不再写一次。

第一次学 Agent，可以沿[入门路线](../README.md#从一笔订单到修改代码)走到[第 13 章的审批](../book/13-gate.md)和[第 17 章的独立测试](../book/17-repair.md)。准备参与开发，直接看[下一次实验](#下一次从这里开始)。想判断一项能力做到了哪一步，查[已有实验](#已有实验从哪里复跑)和[原版清单](#清单怎样复核)。

- 验收平台为 macOS。保留其他系统已有代码和历史观察，暂不扩展 Windows、Linux 适配。终端、子进程和沙箱都在 macOS 上观察真实效果。
- 默认使用脚本模型和回环服务，分别运行原版 DSH、课程 Go、课程 TypeScript。原版基线保持不变。每次只改变一个条件，分开记录预期、实测和还没测到的部分。
- LSP 与外部连接器各做[一个真实小实验](#两个小实验做到哪里停)。通用 MCP 管理和 OAuth 单独排期。

## 开发顺序

**先完成 P0 的三步。** P1 接入插件、命令行、Web 和外部工具，P2 再验证远程与桌面。行尾编号指向下方的原版清单，只标出相关入口。各项实测范围见[对齐账本](parity.md)。

| 顺序 | 要解决的问题 | 交付时怎样判断 |
| --- | --- | --- |
| P0 ① 单次审批 | 同一轮先写文件、再调用 Bash，第二次还会问吗？ | 先做[两次调用](#再补一轮里的两次调用)。逐笔对上审批、工具结果、文件和模型收到的内容。R05–06、M07–09、B03、B06。 |
| P0 ② 取消与重开 | 等审批时取消、开着终端改权限、写完后退出，各会留下什么？ | [分开三个时点](#第二步分开验证取消改权限和重开)。核对有效权限、作业退出、持久化记录以及下一次请求。R02–03、M02–07、M09–11、B01–03、B05–07、B12、D03。 |
| P0 ③ 修一道真实练习 | Agent 能否只改该改的文件，自己声称完成后还经得住检查？ | 用[第 13 章的起点](#第三步让-agent-修第-13-章)做拒绝、批准和中断三次独立实验。只准改一个文件，验收程序单独运行，重开不重复写。M08、B07、D01–02、A01。 |
| P1 ① 插件和宿主 | 装上插件、更新失败、再卸载，模型各能调用什么？ | 对照 Cordis 的依赖、作用域与命令，跟踪技能和工作流。安装、运行、重启后各调用一次，更新失败时旧工具仍能完成原任务，卸载后不再执行。M01、B04、B08–09、B13、D05。 |
| P1 ② 日常开发 | 能否从 CLI、编辑器和本机 Web 完成同一道题？ | 沿[编辑器审批](labs/acp.md)和[应用 SDK](labs/sdk-app.md)接入工作区、模型与设置。先走命令行，再逐个入口实操流式回答、审批、取消、查看修改、查询和恢复。沿用 P0 的独立验收，另测账号授权。B11、D01、D04、A01–02。 |
| P1 ③ 外部工具 | 服务撤下后，旧请求还会送出去吗？ | 核对 MCP 注册、授权、撤销、断开和资源释放，再用真实 `gopls` 与只读 Git 查询完成[两个小实验](#两个小实验做到哪里停)。M11、D05。 |
| P2 ① 浏览器与远程操作 | 能检索网页以后，怎样证明 Agent 操作了页面或远程工作区？ | 用受控页面、macOS 窗口和 SSH 工作区分别观察实际变化、拒绝、断开与恢复。B10、B14、D02、D06。 |
| P2 ② 桌面与交付 | 从 macOS 应用打开项目、交付附件、退出再重开，会留下什么？ | 核对应用通信、实际文档、附件、打包与退出清理。追踪只送往本地接收端。B14、D04、D06、A02。 |

## 下一次从这里开始

**先猜结果。** 你批准 Agent 把 `21` 写进 `quote.txt`，它接着想用 Bash 在 `receipt.txt` 写下 `sent`。你只同意了第一件事。磁盘上应有几个文件？模型凭哪一条消息知道第二件事没做成？

这里有三道独立的检查。工具清单决定模型能看到什么。审批决定这一次调用能否继续。沙箱限制进程真正能写到哪里。只看最终少了一张收据，分不清用户拒绝、命令没启动和文件系统拒绝写入。

### 先复跑已经成立的结论

在仓库根目录执行第一行，只用 Go 即可。后两行需要先按[本地运行](../README.md#本地运行)安装 Node.js 依赖，使用没有配置原版测试环境变量的终端。

```sh
(cd go && go test -count=1 -v ./learn -run '^Test(13Gate|17Repair)$')
npm run build
node --test --test-name-pattern='^chapter (10 SDK project .* gates a patch|37 SDK interrupted writes |5[3478] )' tests/contract.mjs
```

| 观察位置 | 原版与课程已有的证据 | 还不能推断什么 |
| --- | --- | --- |
| [第 13 章](../book/13-gate.md)和[补丁测试](../tests/contract.mjs) | Go 练习向同一路径申请两次写入，审批回调执行两次。SDK 的 `gates a patch` 先批准补丁，再拒绝删除，文件仍在。 | 换成另一种工具，还会发第二次询问吗？ |
| [第 53、54 阶段](labs/sdk-parity.md#48-一次审批怎样放行工具) | Bash 的逐次批准、拒绝、取消及参数错误各有检查。 | 如果 Bash 被拒，模型能否在同一轮同时看到第一笔成功和第二笔失败？ |
| [第 57、58 阶段](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入) | 持久终端还开着时，原版可以先记下预设名，再拒绝切换实际沙箱。 | 如果在审批挂起时改预设，等批准到达，哪个模式会生效？ |
| [第 37 章的三笔写入](original-dsh.md#在第二笔审批时关掉进程) | 九种写者与接手者组合分别识别了已完成、结果未知、未启动。另有[截取日志的重建实验](../book/37-outcome.md#3验证文件没有被偷偷写第二次)。 | 若在 Bash 写出收据后、工具结果落盘前实际中断，接手者会再执行一次命令吗？ |

上面的 Node 命令默认只测课程双端。要让原版 DSH 参加，按[项目及 Hook 入口](sources.md#工具目录更新与调用时点)、[审批入口](labs/sdk-parity.md#48-一次审批怎样放行工具)、[权限入口](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入)和[命令插件与 Cordis 版本](labs/sdk-parity.md#53-活会话怎样切换权限预设)准备固定版本。将对应的 `DSH_TEST_PROJECT_*`、`DSH_TEST_APPROVAL_*`、`DSH_TEST_PERMISSION_*` 变量在同一个终端中导出。只设置项目入口不会启用另外两组原版测试。

```sh
node -p 'require(process.env.DSH_TEST_PERMISSION_CORDIS_ROOT + "/@deepseek-ai/cordis/package.json").version'
node --test --test-name-pattern='^chapter (10 SDK project Original gates a patch|37 SDK interrupted writes (Original to |.* to Original )|5[3478] Original )' tests/contract.mjs
```

先核对第一行打印的版本是 `4.2.0-alpha.2`。[预加载器](../tests/official-cordis.mjs)会拒绝其他版本，此时宿主可能只看到 `SDK closed before response`。第二行应选中 12 项，包含 1 项补丁审批、5 种涉及原版的写入交接、6 项 Bash 审批与权限实验。两组复跑都通过，才有了下面新实验的对照起点。

### 再补一轮里的两次调用

1. **固定输入。** 在[共享契约](../tests/contract.mjs)找到 `withProject` 和 `projectApproval`。创建独立工作区，打开 `approvalRequests`。默认 Hook 只匹配文件变更，本例显式匹配 `^(write|bash)$` 并对两者都返回 `ask`。先确认两种工具都出现在请求里。
2. **分成两步。** 给 `begin` 传两组调用 `[[writeCall], [bashCall]]`。一次用户输入带来三次模型请求。第一次返回写文件指令，第二次带着写入结果请求 Bash 执行 `printf sent > receipt.txt`，第三次把 Bash 的结果交回模型。现有 `batch` 辅助函数固定检查两次请求，直接用它会把正常的第三次请求判成失败。
3. **只改变第二个回答。** 第一笔固定答 `allowed-once`。在第二笔的 `approval/request` 到达时暂停，确认报价已写、收据尚未出现。按工具 `callId` 关联请求，回复时用对应的 RPC 帧 ID。若工具先完成却没有第二次询问，测试立刻报错。拒绝组和批准组都从空目录开始。
4. **先看原版，再写断言。** 顺着[原版 `serviceAsk` 与 `checkGuards`](../book/13-gate.md#4从原版-dsh-的代码里找出审批在等谁)看许可和取消的顺序，再读 [Go `requestToolApproval`](../go/cmd/dsh/sdk_approval.go) 与 [TS `SDKApproval.ask`](../ts/sdk-approval.ts)。下面是待验证的预测。原版如果表现不同，先记录差异及触发条件。

| 第二笔回答 | 预计磁盘效果 | 预计第三次模型请求最后一条消息 |
| --- | --- | --- |
| `rejected` | `quote.txt` 为 `21`，没有 `receipt.txt` | Bash 的 `tool_result` 带错误标记。另在 SDK 事件核对 `APPROVAL_REJECTED`。 |
| `allowed-once` | 报价仍为 `21`，收据为 `sent` | 同一个 Bash 调用 ID 对应成功结果。 |

两组都应收到两次审批请求。对照组预期实际运行一次 Bash，拒绝组预期零次。若两组都没有收据，可能是命令根本没跑。若两组都有收据，检查第二笔是否绕过了审批。把失败输入和第一次出现分歧的位置写回第 13 章，再把实测范围写进[对齐账本](parity.md)。

### 第二步，分开验证取消、改权限和重开

- **审批还在等待。** 将第二笔的答复换成 `cancelled`，再独立测试宿主断开。分开记录主动取消与审批通道不可用。对照[第 53 阶段](labs/sdk-parity.md#48-一次审批怎样放行工具)和[第 37 章](../book/37-outcome.md)，不根据文件缺失倒推具体错误码。
- **审批期间切回只读。** 在第二笔等批准时发出权限命令。分别让持久终端保持打开和事先退出，观察请求获准后能否写出收据。沿 [Go `executePermission`](../go/cmd/dsh/sdk_permissions.go) 与 [TS `executePermission`](../ts/sdk.ts) 核对预设名称、实际 `sandbox/mode`、命令回执和文件。复用[原版目录选择规则](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入)，工作区外的检查文件也要避开系统允许写入的临时目录。再按[作业停止实验](original-dsh.md#主进程退出之后的清理)查子进程和清理标记。
- **写者突然退出。** 让 Bash 每次执行都向收据追加一行 `sent`，防止重复覆盖看起来只写了一次。第一组让命令写完后停住，确认文件有一行、[日志](../tests/sdk-interrupted-writes.mjs)已有调用但还没有对应结果，再结束 SDK。第二组等结果落盘后再结束。两组都重开两次，数收据行数，核对恢复时有无补发、下一次请求看到的结果。保留[父子交接缺口](original-dsh.md#进程退出时的交接)和[日程缺收据](labs/calendar.md#6提醒已送到下一分钟能再送吗)作为独立回归样例。

### 第三步，让 Agent 修第 13 章

第 17 章里，宿主能自己运行检查器。现在换成仓库中实际存在的 Go 练习。每组用一份全新副本，在副本的 `go` 目录执行，保留日常作答。

```sh
go run ./cmd/learn -solo 13
go test -v -count=1 ./_solo13 -run '^Test13Gate$'
```

1. 先确认失败落在“应只问一次且拒绝后保持原文”，审批次数为 0。生成练习后，记录工作区文件清单与内容摘要。`_solo13` 被 Git 忽略，单看 `git diff` 会漏掉练习中的改动。
2. 让 Agent 读取失败信息，找到 `EditGate`，解释拒绝为什么失效，再申请修改 `_solo13/13_gate.go`。拒绝时，所有文件保持原状且测试仍失败。批准时，只允许目标文件变化，宿主另起进程复跑同一测试。第三组在写完后中断，核对日志和实际写入次数，重开后不能重复改写。
3. 工具、模型都无权修改验收测试。读者要能回答“如果给同一路径永久放行，哪条断言会抓住它？”用[计数测试](../go/learn/13_gate_test.go)解释，再沿[第 17 章的原版对照](../book/17-repair.md#5对照原版-dsh哪些职责留给宿主)说明谁决定任务完成。

**每步怎样收尾。** 先记录原版的固定版本、入口、输入和可见结果。若有差异，留下会失败的契约，再分别修改 Go 和 TS。若已一致，保留覆盖该场景的回归测试和解释。同步补最早受影响的章节，给读者一个只改一处条件的练习。[实现账本](IMPLEMENTATION.md)记录实际命令、结果和未测部分，[可读性复盘](teaching-research.md#以后怎样检查一章是否讲清楚)用于复核讲解。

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
| M09 | `sandbox` `sandbox-policy` `subprocess` `pty` `terminal-bash` `persistent-bash` | 部分 | 本机 PTY、[macOS 沙箱](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入)与[同组子进程停止](original-dsh.md#主进程退出之后的清理)已测。跨组进程与异常退出的资源回收未覆盖 |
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
| D03 | `subagent` `team` `jobs` `interaction` `plan` `goal` `todo` `workflow` `schedule` | 部分 | [团队](../book/75-teamflag.md)与[子任务](../book/114-depth.md)、[作业](../book/81-jobslot.md)、[命令](../book/137-slashline.md)和[工作流](../book/164-flowinput.md)均有实测。[日程](labs/sdk-app.md#6到期提醒怎样进入会话)已验证七类记录、旧表读取、收件箱投递与回执。[旧提醒恢复](labs/calendar.md#6提醒已送到下一分钟能再送吗)已覆盖两种队列、已消费与缺收据。跨主机、自动创建目的会话和后台作业重建另验。 |
| D04 | `api` `account` `credentials` `identity` `settings` `telemetry` `feedback` | 部分 | [账号生命周期](../book/215-serviceorigin.md)、凭据引用与反馈导出有实验。未使用个人账号、真实登录网站或线下身份。宿主偏好、遥测和完整应用装配待核对。 |
| D05 | `bundle` `preset` `boot` `host` `extensions` `ptc-runtime` `skill` `mcp` `connector` `lsp` | 部分 | [MCP](../book/90-rpcpair.md)有标准流、HTTP 和按需加载，[程序运行时](../book/162-ptcstop.md)提供隔离执行和工具绑定。MCP 管理、OAuth、宿主与市场仍待补。连接器和语言服务按[两个小实验](#两个小实验做到哪里停)验收。 |
| D06 | `client` `acp` `typert` `ssh` `web` `browser-use` `computer-use` `shared-texture` `document` `deliverables` | 部分 | [第 143–151 章](../book/143-viewblocks.md)完成 Web 会话只读下载的两个路由和本机命令。[编辑器协议](labs/acp.md)、[交付与 Office](labs/sdk-app.md)已有客户端和实际文件实验。完整 Web、桌面宿主、浏览器与远程操作仍有缺口。 |
| D07 | `experimental` `test-support` `util` | 支撑 | 研究性组件、测试支持和工具库按具体需求对照 |
| A01 | `cli` | 部分 | [单次任务](../book/372-oneshot.md)、最小 SDK、编辑器 ACP 与 SDK 应用可运行。[390–405 章](../book/390-argprefix.md)核对五套配置的选择、替换、YAML 和 Schema。[406–417 章](../book/406-plugintail.md)核对插件管理、精确授权、本地离线安装、依赖拒绝与恢复。[418–425 章](../book/418-appshape.md)将受控的包层接入运行中的工具和归档，核对卸载后的工具恢复。仍缺任意第三方声明收集、通用 Cordis 装配、完整交互终端和真实包源验证。保留[宿主环境差异](original-dsh.md#管理插件时究竟改了哪一层) |
| A02 | `desktop` `desktop-host` `web` | 缺实现 | 本仓库的本机阅读器用于学 Go。原版客户端应用尚未实现 |
| A03 | `desktop-publisher` `plugin-market-generator` | 支撑 | 构建与分发工具单独评估，不计入执行循环的验证 |

复查一行时，先找到原版实际打开该功能的配置，再找执行符号、输入、持久化和退出路径。能跑发行版时用同一份夹具对照三端。只有静态阅读的格子继续标为待验。
