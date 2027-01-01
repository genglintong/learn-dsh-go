# 设计与实施账本

第一次来从 [Go 主线](../book/README.md) 进入。这里按本次实现、验证方法和历史阶段记录进展。章号是读者的实现顺序，三位课号是可以回查的小实验，教学快照和 SDK 阶段沿用各自编号。历史记录反映当时的验证范围，以本页顶部最新一轮实测为准。

## 从一次审批到修好一道练习

2027-01-01，下一项是[同一轮里先写报价再用 Bash 写收据](go-gaps.md#下一次从这里开始)。[开发顺序](go-gaps.md#开发顺序)把这项实验、取消与恢复、修复真实练习分成三步。本次整理计划并复跑已有用例，尚未实现这三项组合实验。

- **Go 起点。** 在 macOS 上按[复跑命令](go-gaps.md#先复跑已经成立的结论)运行 `Test13Gate` 和 `Test17Repair`，两项通过。在全新副本中生成[第 13 章单练](go-gaps.md#第三步让-agent-修第-13-章)，`Test13Gate` 先因审批次数为 0 失败。手工换入参考实现后通过。核对单练目录下 26 个 Go 文件的内容摘要，只有 `13_gate.go` 改变。此时 Git 仍显示工作树干净。
- **SDK 对照。** `npm run build` 后用[两条筛选命令](go-gaps.md#先复跑已经成立的结论)分别运行课程双端 18 项、涉及固定原版的 12 项，全部通过。覆盖补丁审批 3 项、三种写者与接手者的 9 种组合、Bash 审批和权限预设 18 项。使用脚本模型和本机回环服务。
- **复跑时的故障。** 第 57、58 阶段的原版进程曾在握手前退出。直接加载[预加载器](../tests/official-cordis.mjs)确认指定目录解析到 Cordis 4.2.1，版本检查拒绝启动。指向 4.2.0-alpha.2 后复验通过。这里的启动失败与[原版运行时分派错误](labs/sdk-parity.md#53-活会话怎样切换权限预设)发生在不同位置。

## 取消工作流不能靠还在排队的孩子

- 在 `go` 目录设置 `GOMAXPROCS=3` 重做 `go test -short ./...`，[第 168 章的取消实验](../book/168-flowslots.md#谁来叫停正在等待的任务)卡在第一个任务。旧测试只设计了由第二个任务发起的取消。`GOMAXPROCS` 为 1、2、3 时默认只有一个位置，4、5、6、12 时能启动第二个任务。
- 保留 `Config.Slots` 与 `Run.Drive` 的行为。修改[测试](../go/internal/workflow/engine_test.go)指定一个和两个位置，分别核对启动名单、等待完成数、终止状态及取消来源。`GOMAXPROCS=3 go test -short -count=10 -timeout=11s ./internal/workflow` 从超时变为通过。七种并行度各复跑五次，另运行 `GOMAXPROCS=3 go test -race -count=20 -run '^TestWorkflowChildDrain$' ./internal/workflow`，均通过。
- 按[原版项目入口](sources.md#工具目录更新与调用时点)准备固定版本，在仓库根目录执行 `node --test --test-name-pattern='^SDK workflow .* (enforces one concurrent slot|background shares owner capacity|admission resumes the first ready pipeline)' tests/contract.mjs`。原版、Go 和 TS 的单名额与总量上限、后台作业取消、双名额流水线共 9 项通过。这里的后台取消和上面的 Go 子任务回收是两个实验。

## 交付前先在阅读器里找一遍原版

- 第 37、38、82 章新增的五处链接有行号，原来的小课检查却漏过了普通文字链接。`(cd go && go test -run '^TestReadingGuideKeepsChapterContext$' ./cmd/book)` 发现这些位置拿不到对应章节的导读。现在[源码导读](../book/reading.md)分别解释审批开始、模型选择、锁文件身份、停止请求和进程组清理。
- 将改过的 `tests/course.mjs` 放回修复前的目录，第 37 章的六处链接只识别到四处，测试如期失败。修复后 `node --test tests/course.mjs tests/privacy-test.mjs` 与上面的 Go 测试通过。按[固定提交](original-dsh.md#复跑的方法)重建摘录，`npm run compare:book -- ../original-dsh` 逐字核验 1,646 段源码。这个数字只衡量阅读材料。

## macOS 作业取消与权限对照

- [第 82 章](../book/82-handoff.md)新增两种关闭输出的子进程。旧实现提前强停，Go 和 TS 都缺少清理标记。修复后[三端的四组测试](original-dsh.md#主进程退出之后的清理)共 12 项通过。`(cd go && go test -race -count=1 ./internal/jobs ./internal/timer)` 通过。
- [权限预设](labs/sdk-parity.md#53-活会话怎样切换权限预设)固定 Cordis 版本后，第 57、58 阶段的原版对照通过。另跑第 53、54 阶段，原版按次批准、拒绝、取消、无审批通道及参数检查通过。记录了 Cordis 4.2.1 聚合错误与固定源码的区别。

## 审批未答时关机，再换模型

- [第 37 章](../book/37-outcome.md#4三张写入申请第二张还在等你点头)在第二条 `tool/call` 持久化后直接结束写者。第一次重开换模型，第二次重开读文件。按[原版入口与 Hook 配置](sources.md#工具目录更新与调用时点)运行 `node --test --test-name-pattern='SDK interrupted writes |^chapter 10 SDK project .*gates a patch' tests/contract.mjs`，9 对接手和 3 个单次许可测试通过。
- 只收 RPC 通知曾让原版在第二条调用落盘前就被杀。改为观察完整日志行。另发现测试机暂存的原版 Hook 依赖链接失效时，写入可以在没有审批请求的情况下结束。已在独立临时目录恢复同版依赖，且测试遇到无审批的完成事件立即失败。开发机插件依赖不写进课程仓库。
- 另复跑父子消息恢复、读写前缀、子任务中止、应用模型选择和主机默认值等 65 项，课程端和指定原版入口的覆盖面以各测试名为准。没有向计费模型发请求。

## 日程收据与会话空闲

- [收银台重开](labs/calendar.md#6提醒已送到下一分钟能再送吗)先复现 Go 和 TS 过早创建下一次消息的失败。现在恢复旧提醒沿用原 ID，等待整个会话空闲。用空白临时主目录和真实 SDK 的 Zstd 日志复跑。无收据的独立停机点保留原版行为，观察到同一到期点的两个请求。
- `(cd go && go test -race -count=1 ./internal/schedule ./cmd/dsh -run 'Test(RecoverReminderBatch|ReminderReadmission|DeliveryWaitsForInboxNotModel|FailedDeliveryCanBeRetriedByOneWriter)')` 通过。分别检查失败重试、同批等待和消息身份。两门课程运行时另测同 ID 改写正文的拒绝路径。
- 开启[原版项目入口](sources.md)后跑 `node --test --test-name-pattern='checks the last reminder before the next occurrence|^DSH calendar |DSH sdk .*(due reminder|persists schedules|calendar)' tests/contract.mjs`，33 项通过，含三端各四个停机点。恢复请求和模型到达可以交叠，测试允许先到的模型通过检查，不要求恢复 RPC 先返回。`node --test tests/course.mjs` 9 项通过，`npm run compare:book` 核对 1641 段源码与 2253 个上游链接。

## macOS 上的恢复、写权和交接

- [第 38 章](../book/38-lease.md)将子档结束、父档入队、模型消费拆成三步。`go test -count=1 -v ./cmd/dsh -run '^TestRelayRecovery$'` 先重做旧实验，再用[三方实验](original-dsh.md#进程退出时的交接)观察两次重开。原版、Go 与 TS 对父档入队前的缺口行为一致。实测 21 项通知与 9 项旧写者竞争。
- 另有 3 项路径替换。两次替换之后，修复前 Go 与 TS 都只打开一次，原版打开三次。现在常规文件的重新打开、竞争拒绝和耗尽次数均已按原版核对。新增 `go test -v ./internal/filelock` 展示句柄与路径在何处不再对应。两端另保留拒绝符号链接的保护。
- 对照命令在[原版实验](original-dsh.md#进程退出时的交接)。平台为 macOS，实际运行固定发行包，模型由本机脚本响应。锁测试只改一次性测试二进制和指定的临时锁。

## 独立教学版与交付检查

2026-12-31，教学版保留 450 章 Go 实作、100 个小实验和 14 个按教学顺序组织的快照。原版基线仍是 `0.2.3-alpha.3` / `841f76d3`。学习入口见[第一课](../book/01-ask.md)，复查交付物见[源码交付清单](publication.md)。当时计划的交接实验见[恢复、写权和交接](#macos-上的恢复写权和交接)。

| 复核对象 | 操作与实际观察 |
| --- | --- |
| 读者的第一条路径 | 在一次性副本逐章运行 01–17。起点均能编译并在本章断言失败，换入参考实现后通过。01–07 使用空模块缓存并关闭下载。核对正常、拒绝、无效数量三种报价，运行两种修复入口，再单练第 450 章，已有作答保持不变。 |
| 教学快照 | 沿用 `lesson-*` 的名称，各阶段 Go、TS、测试源码与原练习逐字一致。`npm run check:snapshots` 在临时克隆核对九组小课和第 09 阶段 SDK，十组均从失败到通过。 |
| 阅读器与对照 | 用浏览器在 1440、810 和 390 像素宽度核对目录、授权、贡献、安全和日程页面。报价数量由 3 调至 4，结果从 21 变到 28。第 04 章能并排定位 Go 与原版。`npm run compare:book` 核对 315 个源文件的 1641 段摘录，另校验 HMR 与计时器的独立声明。 |
| 原版链接 | 用固定提交的 Git 对象复查 2248 个去重后的链接。把 102 个指向文件的目录地址改为文件直链。`applyLiteralEdit` 的旧链接越过文件末尾，改为函数所在的第 853–873 行。检查已加入 `npm run compare:book`。 |
| 许可与隐私 | [原创内容和引用材料分别标示许可](../THIRD_PARTY.md)。`npm run check:privacy -- --history` 检查可达历史。用合成记录复现仅存于标签历史的旧文件、注释和提交消息。Gitleaks 的端口夹具告警按[交付说明](publication.md#怎样复核通用密钥告警)复核。 |
| 依赖 | Node.js 22.23.2 使用官方锁定包。`npm ls fflate --all` 确认 Office 和导出共用 0.8.4，`npm audit` 未报告问题。两端的 Office 声明交接、PDF 转换、渲染和重算共四项通过。Go 1.26.12 完成 `go mod verify`、`go mod tidy -diff`、构建和 vet。用 Go 官方数据库（2026-12-16）在 `go` 目录执行 `govulncheck -scan=package ./...`，在 `go/cmd/dsh` 执行 `govulncheck -scan=module`，此次无命中。 |
| macOS 沙箱 | 隔离的 `HOME` 位于 `/tmp` 时，原来的第 57 阶段把本就可写的目录当作禁止写入的目标。单改 `TMPDIR` 仍失败，移动 `HOME` 后通过。测试现在核对物理目录再选父目录，保留沙箱实现和拒绝断言。两种临时目录配置下 Go、TS 都通过。详见[权限预设实验](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入)。 |

本轮使用本机回环和合成输入，另用固定发行包核对 6 份内置包、234 条插件声明，用固定源码复跑日程规则和 RPC。下方各阶段记录中的真实模型、原版发行包和其他平台结果保留当时的范围，不计入本次验收。

## 课程与开发计划整理

2026-12-30 以第 450 章完成时的代码为实现基线，原版固定在 `0.2.3-alpha.3` / `841f76d3`。当时先整理课程，再以[父子会话交接](original-dsh.md#进程退出时的交接)为第一项故障对照。macOS 是唯一目标平台。LSP 和外部连接器各做一项真实验证，见[验收边界](go-gaps.md#两个小实验做到哪里停)。原版条目、已知差异和已测行为仍分开记录。

- [阅读路线](../book/README.md#按问题选章节)从工具循环、审批走到独立验收，再按问题进入后续章节。[复盘](teaching-research.md#可读性复盘)记录编号、练习隔离、源码定位和课堂反例的改进。未更改 Go、TS、测试或读者的练习。
- 在 macOS 的临时副本用 Go 1.25 依次生成 01–05，每章都先在目标测试失败，换入参考实现后通过。`shop 3`、`shop -status-only 3`、`shop 101` 的第 4 条消息依次为 `total:21`、`tool_denied`、`invalid_arguments`。单练 37 的失败保留在独立目录。`go run ./cmd/repair` 先复现错误，再通过 1、3、100 三组检查。
- 把第 193、429、433、450 章新增的 Go 片段分别放进临时副本对应测试的末尾。`go test -count=1 -v ./learn -run '^Test(193Cell|429SecondLook|433EditorHello|450PresentDesk)$'` 四项均通过。另跑了拒绝回填、购物篮检查点、MCP 换表、编辑器写入、已有接管与三项日程测试。使用脚本和本机回环，未调用外部模型。
- 修改前 `TestPublishedLinks` 报告 9 处缺失目标，涉及日程讲义和输入表。读者现在可在[应用实验第六节](labs/sdk-app.md#6到期提醒怎样进入会话)跑最小例子，再从本机编辑器读 `docs/labs/calendar.md`。当时独立 Markdown 与 JSON 尚未加入阅读器，后续已补齐。用本机 Chrome 在 1440、810、390 像素宽的窗口点击了首页、选章、第 429 和 450 章、日程实验和计划中的交接入口。
- 在 `go` 目录分组运行 `go test -count=1 ./learn ./cmd/book` 和 `go test -count=1 ./cmd/book ./cmd/learn ./cmd/repair` 均通过，包含练习起点和进阶替换测试。`node --test tests/course.mjs tests/privacy-test.mjs` 11 项通过。另查了本次涉及的 18 份文档中 2973 个本地链接，包括 1111 个带锚点的链接。
- `npm run compare:surface -- "$DSH_UPSTREAM"` 核对 SDK、配置、包和应用名称，`npm run compare:book -- "$DSH_UPSTREAM"` 逐字核对 1641 段固定提交摘录。此次没有重跑所有双语言契约。

## 第 433–450 章与日程实验

1. [433–442](labs/acp.md) 从编辑器标准流开始，用真实 ACP 客户端和临时收银台验证只读会话批准一次写入、模型切换、MCP、取消及重开。Go 与 TS 各自启动。
2. [443–450](labs/sdk-app.md) 使用应用 SDK 配置，沿技能、时钟、公开 API 目录、文件交付和文档输出逐步比对。用 `npm run compare:applications -- "$DSH_UPSTREAM"` 核对 127 个服务、106 个事件、1552 个类型和 45 份技能资源。
3. [日程实验](labs/sdk-app.md#6到期提醒怎样进入会话) 用 `npm run compare:calendar -- "$DSH_UPSTREAM"` 复跑原版 106 个 RRULE 和 95 个 Cron 测试。两端共用 292 组 RRULE、197 组 Cron、91 组时间记录和 48 组读档样本。到期通知与外部修改通知走不同的收件箱。
4. 新增 18 章都已在临时目录验证基础和进阶练习的起始失败与修复通过。浏览器逐章核对 72 种输入、54 个原版对照步骤。`npm run compare:book -- "$DSH_UPSTREAM"` 核对 1641 段阅读器摘录。三端日程回归共 21 项通过。模型请求发往本机回环夹具。阶段收尾以定向回归为准，未重跑全部历史契约。

## 第 390–432 章连起来怎样验收

先跑[一笔订单的五个检查点](labs/launcher.md#一笔订单的五个检查点)，再挑一个猜错的结果进对应章节。五个测试各自建店，方便单独重复。查价看模型的第二次请求，写入看落盘文件，执行远端工具看打印机收到的次数。每次都先确定哪一方能提供证据。

- 从暂存树另取一份源码，使用空的个人目录、Go 1.25 和已有的 Go 依赖缓存，设置 `GOPROXY=off`，从命令搜索路径中移除 Node。跑通前五章的订单示范和只查状态分支，再逐段运行[启动器](labs/launcher.md)、[库存插件](labs/plugin-command.md)、[从店铺到收据](labs/tool-activation.md)、[店铺打印](labs/live-tools.md)中合计 16 段只需 Go 与系统命令的实验。新增的五项连跑命令算其中一段。第 414、417 章还会打印实际选择的包、重装参数和执行后锁文件状态。
- 在 Chrome 中重跑第 390–432 章全部 153 种输入，逐步打开 129 处原版对照。分别用 1440、810、390 像素宽的窗口从两份首页进入订单实验，逐一打开五份测试源码。另在首页把数量从 3 调到 4，核对第六步结果由 21 变为 28。更新[阅读器](../book/assets/reader.png)和[第 04 章对照](../book/assets/compare.png)的浏览器截图，核对显示总数、源码和图像元数据。
- 固定提交下 `compare:surface` 核对了 16 个 SDK 名称、37 项最小配置、74 项附加配置、56 个包目录和 6 个应用目录。`compare:launcher` 核对了 6 份内置包与 234 条插件声明。`compare:book` 核对 Go 主线 1550 处与小课 112 处引用。多处引用可以指向同一个源码片段。

### 用原版进程复跑

在仓库根目录完成依赖安装和构建，按[启动器](sources.md#启动器与内置配置声明)、[包管理](sources.md#插件管理与包查找)、[命令 Hook](sources.md#工具目录更新与调用时点)设置七个环境变量，按[终端对照](original-dsh.md#同一单价与两个进程)把 `pwsh` 加到当前进程的搜索路径。以下命令在 macOS 使用固定发行包 `0.2.3-alpha.3`、真实离线 pnpm、PowerShell 7.7.1 和回环模型。检查输出里确实有 `Original` 和实际安装、审批、终端用例。缺少可选组件时，测试数量会变。

```sh
boot='^CLI launcher |^CLI plugin |^CLI headless |SDK headless projection|SDK plugin offline |SDK plugin packages |bundle boot|^SDK delivery |SDK projection config'
tools='^SDK mcp |^SDK PTC |^chapter 10 SDK project |^chapter 10 SDK post |^chapter 10 SDK review '
terminal='SDK PowerShell |SDK terminal privacy '
DSH_TEST_PWSH=1 node --test --test-name-pattern="$boot|$tools|$terminal" tests/contract.mjs
```

合并运行 740 项通过，零失败、零跳过。启动、包管理与交付 451 项，动态工具、项目文件与策略 245 项，PowerShell 和终端隐私 44 项。这里包含三方对照、跨端接手和仅针对课程端的约束检查。下面分组记录的同一批测试只计一次。

### 整仓回归与独立副本

- 仓库根目录执行 `npm ci --prefer-offline --no-fund --no-audit && npm run verify`。格式、静态检查、构建与 Go 测试通过。`cmd/learn` 用时 327 秒，沿用 Go 默认超时。Node 测试共 2031 项，2011 项通过，零失败，20 项依赖 PowerShell 的场景按默认配置跳过。按完整测试名在上述 740 项中核对，20 项均实际执行通过。两次运行的数量有重叠。
- 增补第 414、417 章的输出和恢复后清单断言后，单独复跑这两章的四个练习起点与解答，在 `go` 目录运行 `go test -count=1 -race -run '^TestDeep41(4|7)' ./internal/plugin`。再跑一次 `go vet ./...` 和 `go test -count=1 ./cmd/book ./internal/plugin ./internal/launcher ./internal/mcp ./harness ./learn`，全部通过。
- 在仓库外用 `git archive` 从待交付目录树取出没有 Git 历史、依赖或构建产物的副本。使用本机依赖缓存执行 `npm ci --offline --no-fund --no-audit --ignore-scripts` 和 `npm run build`，两端都能构建。`node --test tests/course.mjs` 的 7 项检查、订单的 5 个测试入口和[工具目录实验](labs/live-tools.md#5让两个会话共用一个真正的-mcp-进程)不带原版运行的 14 项检查均通过。

## 一条工具调用遇到三次换表时机（第 426–432 章）

先运行[店铺打印实验](labs/live-tools.md)。在 `go` 目录执行 `go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$'`。五组输入使用同一个调度器和可计数的内存打印机，分别核对策略检查次数、错误、已发送次数和下一次打印的序号。

- 第一轮对照确认三处差异。工具名与结构相同，旧调用在模型答复前或审批中换表后仍然发出。按需加载的名字在下架再上架后仍显示已经加载。原版三项通过，Go、TS 共六项失败。用[同一代目录与加载选择](protocol.md#工具目录在一次请求内发生变化)修正。继续验证工具已经发出后换表，两次调用分别交回 1 号和 2 号，保留已开始的工作。
- 再让拒绝策略同时匹配失效工具和普通不存在的名字。起初两端过早返回 `UNKNOWN_TOOL`，原版返回 `HOOK_DENIED`。而只能通过程序调用的 `read` 应当在策略前拒绝，并提示 `run_code`。把这两条路径分开，加入程序绑定、错误说明和策略次数断言。见[三端证据](original-dsh.md#同名工具在执行前后发生变化)。
- 按[源码索引](sources.md#工具目录更新与调用时点)指定固定发行包和同版本命令 Hook，七组定向对照共 21 项通过。扩大到 MCP 105 项、程序工具 53 项、项目文件 62 项、后置策略与复核 25 项，共 245 项通过，零跳过。两次运行存在重叠。包含两个真实 SDK 会话共用一个本机 MCP 子进程的情形，模型为回环服务，审批由测试客户端答复。
- 在 `go` 目录运行 `go test -race -count=2 -run '^Test(ShopListingBoundary|Deep(42[6-9]|43[0-2])|(42[6-9]|43[0-2]))' ./internal/mcp ./harness ./learn` 通过。临时副本中本组 7 个小练习与 7 个进阶练习均先通过编译、在目标断言失败、补回实现通过。
- 真实 Chrome 操作本组 27 个输入、21 个源码对照点和 390 像素宽的第 429 章。检查高亮、逐步返回、原版链接及四个源码入口。固定提交共核对 1587 段离线源码，涉及 297 个文件。自第 390 章起共新增 43 章，验证 86 个练习起点、153 种阅读器输入和 129 个对照点。

## 从配置包到真实工具（第 418–425 章）

从[识别店铺所用的程序](../book/418-appshape.md)开始，沿装配顺序、两棵配置树、独立的禁用位走到[模型点名调用](../book/425-missingwrite.md)。在 `go` 目录运行 `go test -count=1 -v ./cmd/dsh -run '^TestShopBundleToDisk$'`，用[四组店铺输入](labs/tool-activation.md)对照请求、回执与真实文件。查价结果由本机回环模型提供，检查的是工具链路。

- 第一轮用同样的三个输入分别启动原版、Go 和 TS，原版通过 3 项，课程两端在发起模型请求前失败 6 项。修复宿主选择时只提取内置包，组合补丁时保留完整顺序。继续观察 SDK 清单，发现禁用的文件工具已从请求消失，插件名却还留在清单里。修复两端的清单生成，再测调用和文件。
- 按[来源索引](sources.md#配置包启动与实际工具)执行 `node --test --test-name-pattern='bundle boot|^SDK delivery ' tests/contract.mjs`，83 项全部通过。35 项检查包层启动，48 项检查交付，包含三端用例和课程的限制条件。在独立临时目录使用真实 pnpm 离线安装纯配置包，启动、卸载、重新启动。验证了工具由五项缩到读取一项，再恢复五项，也核对了 SDK 第二次模型请求和会话压缩文件。未请求外部模型。
- 逐段复跑[从店铺到收据](labs/tool-activation.md)，包括在 `go` 目录运行 `go test -race -count=2 -run '^Test(ShopBundleToDisk|Deep(41[89]|42[0-5]))' ./internal/launcher ./cmd/dsh ./harness`。在临时副本验证本组 8 个小练习和 8 个进阶练习都可编译，在目标断言上失败，补回实现后通过。本轮三组共验证 72 个练习起点。
- 在本地 Chrome 操作本组 30 种输入和 24 个原版对照点。用 390 像素宽视口核对第 425 章并实际读取第 422 章用到的两份包层源码。三组共操作 126 种输入和 108 个对照点。`compare:book` 核验 1568 段原版摘录，涉及 296 个文件。
- [行为对照](original-dsh.md#从包到工具的四份证据)限定两类应用宿主、可接受的配置字段和静态注册表。课程没有执行任意插件脚本。运行时换掉同名定义后的身份复查，从[第 426 章](../book/426-listingid.md)开始用 MCP 验证。

这三组改动合并后，按[来源索引](sources.md#插件管理与包查找)设置六个变量，构建后执行下面的命令，共 451 项通过，零跳过。这里合并统计，不再累加前面的定向测试。35 项包层启动已包含在内。

```sh
node --test --test-name-pattern='^CLI launcher |^CLI plugin |^CLI headless |SDK headless projection|SDK plugin offline |SDK plugin packages |bundle boot|^SDK delivery |SDK projection config' tests/contract.mjs
```

额外将练习门禁限制为两个并发时，旧的 `TestStarters` 超过了 Go 的 10 分钟默认上限。每一章新开目录会重复写入前面所有题目。425 章仅解答和测试就会生成 181050 份文件。改为按阅读顺序逐章运行真实生成器，检查后续生成不会替换早期起点，再用独立的空目录直接跳到最后一章，逐份比对前置答案和测试。每题依旧在单独的进程中核对失败断言。在 `go` 目录以 `GOMAXPROCS=2 go test -v -count=1 ./cmd/learn` 复跑，425 个基础起点、411 个进阶起点和跳章检查都通过，整包用时 417 秒。未改超时设置。

## 启动前管理插件（第 406–417 章）

从[谁解释尾部参数](../book/406-plugintail.md)进到[库存插件实验](labs/plugin-command.md)。先把依赖、启用顺序、有效配置三种状态分开，再用一份故障前的清单与锁文件推导恢复动作。Go 和 TypeScript 各自运行管理命令，即使用户补丁坏了也能查看和撤销精确版本许可。支持受控的本地包管理器转交，模型没有得到执行这个入口的工具。

- 先给命令行补验收，原版 14 项通过，两端 28 项暴露缺口。实测还发现本地插件 `fresh` 被原版安装目录中的同名普通包挡住。修正两端查找顺序，在[第 414 章](../book/414-hostlookup.md)把它缩成两个目录的可复现实验，再补上「上层只有空目录」的负例。明确[受限环境与原版的差异](original-dsh.md#管理插件时究竟改了哪一层)。
- 按[源码索引](sources.md#插件管理与包查找)启用固定发行包、原版组件和真实离线 pnpm，联合运行通过 363 项。包括 CLI 单次任务 108、启动器 92、插件命令 67、SDK 事件投影 15 及 SDK 包管理 81。总数包含同场景的多端运行、课程特有的负例，并与上一组重叠。空目录补测另有 Go、TS 各 1 项。macOS 上用 Node 24.22.3 与 pnpm 11.19.0 对无脚本本地压缩包实际做了安装、选择、导出和卸载。预查、晚期冲突、修复失败等通过可控子进程复现。未连接远程包源或计费模型。
- 排查离线测试超时时发现，先替换 `HOME` 再执行 `go run` 会换掉默认编译缓存，冷启动重编译 258 个依赖。先构建、后隔离运行，保留 40 秒限制。另把 Bash 中断实验的就绪标志放到前台子进程里，随后用 `exec` 保持 PID。原版冷启动有一次在标志出现前超时，复测 `persistent-bash-interrupt` 的 7 组输入与 14 次回环请求通过。保留原定时限，未据此宣称所有机器上的冷启动都可重复。
- 在 `go` 目录执行 `go test -race -count=2 ./internal/launcher ./internal/profile ./internal/plugin` 通过。临时副本验证本组 12 个小练习和 12 个进阶练习都先编译成功、在预定断言失败、补回实现后通过。连同前一组共验证 56 个练习起点。两个贯通实验的代码块均在仓库根目录逐段复跑。
- 在本地 Chrome 实际操作 390–417 章的全部 96 种输入和 84 个源码对照点，核对回退、原版链接、行高亮和输出。另用 390 像素宽视口复测第 414 章的「无清单」分支与源码弹层。`compare:book` 核验离线摘录 1548 段，涉及原版文件 294 个。

- 整仓首轮有两项旧断言把「不写缓存」等同于「未初始化任何目录」。用损坏的 YAML 在三端复现，模板的四份文件已生成，会话和存储均未创建。重写两端[目录与输入字节断言](../tests/sdk-projection-cache.mjs)，保留无主目录的分支。合并三端[启动时序用例](../tests/cli-launcher.mjs)后定向跑 5 项通过。[第 393 章](../book/393-bundleorder.md)给出复做方法。

## 配置选择与导出（第 390–405 章）

从 [启动器前缀](../book/390-argprefix.md) 进入，先实做[店铺调价](labs/launcher.md)。Go 与 TS 共同使用六份固定包层和 234 个按插件拆分的声明。两个运行时分别组装有效条目、生成来源分段、收集子树并为当前目标生成补丁约束。没有用原版完整输出替代运行时。

- 指定固定发行包后，`node --test --test-name-pattern='^CLI launcher |^CLI headless |SDK headless projection' tests/contract.mjs` 通过 210 项，包括启动器 92、单次任务 108、事件投影双端 10。单独指定原版组件再跑 `SDK headless projection`，三端共 15 项，前面 10 项有重叠。五套内置模板同工作目录逐字段比对。另用 Ajv 实际验证生成的条目及补丁 Schema。
- 发现重复 ID 末项无效时旧规则仍生效、include 格式有误仍交付部分子项。原版对照确认后修正两端，加入负例。按名称投影的内置范围、未实现的模块执行与声明多重解析见[行为差异](original-dsh.md#启动器如何证明配置来源)。
- 临时副本逐一验证 16 组普通和 16 组进阶起点均可编译、目标断言失败、补回实现通过。阅读器新增 54 个输入场景，浏览器实测第 396 章价格变化和源码定位，以及第 405 章警告与不完整文档的不同退出码。进阶实验中的 3 组纯 Go 命令实际运行，通过 `go test -v ./internal/launcher -run '^TestShop'`。
- 在 `go` 目录执行 `go test -race -count=2 ./internal/launcher ./internal/profile ./internal/plugin` 通过。在仓库根目录按[来源索引](sources.md#启动器与内置配置声明)核验 `compare:surface`、`compare:launcher`、`compare:book`，离线阅读器共 1512 段，涉及 293 个原版文件。

## 单次任务与脚本输出（第 372–389 章）

从 [headless 入口](../book/372-oneshot.md) 追到进程退出。Go 与 TS 分别启动自己的运行时，共用声明式基础配置和回环夹具。测试在隔离目录使用合成任务，关闭上传与遥测。

- 构建后运行 `node --test --test-name-pattern='CLI headless |chapter 10 SDK project ' tests/contract.mjs`，本轮指定固定发行包，单次命令 105 项、文件工具 61 项均通过。三端互读九种组合，换目录时没有请求且归档字节不变。
- `node --test --test-name-pattern='SDK headless projection' tests/contract.mjs` 在启用固定原版组件后通过 15 项，覆盖计量、调用参数、深度、行尾字节预算。默认仅运行课程双端。
- 临时副本中逐题验证 18 组普通和 18 组深度练习的起点失败与补全通过。`go test -race` 定向覆盖 headless、project、cmd/dsh。此前第 355 章的干净副本通过 1732 项，不能用来证明本版全量通过。
- 本阶段留下的配置选择和导出已在第 390–405 章继续。客户端及远程连接的[未完成项](go-gaps.md)保持部分或缺实现状态。

## 插件热更新，第 356–371 章

在 `go` 目录运行 `go test -race -count=4 ./internal/hmr ./internal/plugin`，再运行 `go vet ./internal/hmr ./internal/plugin ./cmd/dsh`。两包竞态检测与静态检查通过。Windows amd64 只做了热更新包测试程序的交叉编译。16 个小练习和 16 个运行时练习均在临时副本中验证挖空版本的目标断言失败和完整版本通过。

从仓库根目录执行 `npm run build` 和 `node --test --test-name-pattern='SDK source reload |SDK live plugins |SDK live session |SDK HMR ' tests/contract.mjs`。原版组件需另指定 `DSH_TEST_AUTH_ROOT` 与 `DSH_TEST_AUTH_NODE`，指向已安装固定原版的模块目录和配套 Node。仅在读取原版 HMR 内部模块的隔离进程中启用 `--expose-internals`。实测 106 组通过，其中 32 组原版。最初的两端测试分别从缺少文件协调、运行实例、源码替换入口处失败。原版更换目录的实验必须安装真实的包解析服务，只移动文件会观测到另外一条重载路径。

同一套组件测试在一个套件内为每个 Go 包生成一份临时可执行文件，逐例启动独立进程，编译耗时包含在 25 秒预算内。限制为每包只许编译一次的实验中，旧版通过 1/3，修改后通过 3/3。插件相关联合回归另通过 271 项，与上述覆盖有重叠。

## 让模型管理插件，第 350–355 章

在 `go` 目录执行 `go test -count=1 -v ./cmd/dsh -run '^TestDeep355ToolDesk$'`。脚本模型先查库存行，使用返回的标识停用，看到待重启，再换一个进程恢复会话和检查实例。第 352 章的起点还能复现浅复制导致嵌套数据一起被删的错误。

在仓库根目录执行 `npm run build` 和 `node --test --test-name-pattern='SDK plugin tool ' tests/contract.mjs`。给 `DSH_TEST_PROJECT_NODE`、`DSH_TEST_PROJECT_BIN` 配固定的原版发行包，增加原版五组。给 `DSH_TEST_PNPM_NODE`、`DSH_TEST_PNPM_SCRIPT` 指定本地已核对的 Node 与 pnpm 入口，增加两个只装本地数据包的跨语言场景。

首次接入前，两端的工具行为断言都未通过。补上并校准用例后，实际验证 27 组，其中原版五组核对页形状、参数与管理失败、只读与工作区两种审批和缺渠道。课程端再验证工具与宿主隔离、审批参数筛选、包与行覆盖、版本豁免、进程关停及真实离线 pnpm 的双向交接。单独改包开关不会清理行覆盖。每个新章节均在临时目录验证两种起点的目标失败及参考解通过。

## 复用第 12 章的调度测试程序

在本轮修复前的干净副本跑整体验收，命令包测试已经结束，Go 调度第一项在 `beforeEach → schedulerPort → build.error` 中断，第二项重新构建后继续。记录能定位到重复构建，原始系统错误号未保留。为排除工具体影响，在临时 PATH 只拦截为调度实验再次运行的 `go test -c`。原直跑路径六项中四项进不了场景，其中一项从 TypeScript 交给 Go 恢复。现在 `npm run verify` 用 `go list` 分组，`go test -o` 一边测命令包一边留存本轮程序，其余包照常执行。随后只向本次 Node 进程传入这份程序，退出清理临时目录。单独跑第 12 章仍有独立构建路径，保留十五秒编译和十秒场景限制。

验收用 `GOFLAGS=-run=TestSDKToolHarness node tests/verify.mjs --contracts '--test-name-pattern=^chapter 12 (Go|TypeScript) SDK (refills|reclassifies|drains)'` 验证复用路径，拒绝调度器二次编译时六项通过。正常环境直跑这六项也通过。`node --test tests/course.mjs` 七项通过。工作树中的一次扩大检查与后续代码编辑重叠，`TestDeepOverlay` 的 21、37、38、336 四项未通过，停止改动后单独重跑通过。后续完整结果以提交快照为准。

## 从安装到故障恢复，第 338–349 章

[查看候选](../book/338-lookupanswer.md)到[安装库存插件](../book/349-packagecounter.md)有三层可复做证据。都不需要登录账号或使用真实插件市场。

1. 只用 Go。在 `go` 目录执行 `go test -count=1 -v ./internal/plugin -run '^TestDeep(339|345|348|349)'`。Go 测试自身作为[实验子进程](../go/internal/plugin/lesson_driver_test.go)，构造乱序详情、两种修复策略、热更新失败后的恢复和一次失败重试。十二章共 24 份练习在临时副本先失败再补回参考实现，读者的练习目录不变。
2. 使用相同的[离线命令替身](../tests/plugin-offline.mjs)和真实子进程。原版、Go 与 TS 共验 20 组包管理行为，包含预检、安装后验收、写坏清单、重建依赖、批准后失败、在途等待与取消、进入应用后拒绝取消、更新与卸载。课程两端各加九组，例如重复编号、并发、静默、修复失败和恢复旧版。见[进程验证](../tests/plugin-package-peer.mjs)和 [Go 测试](../go/internal/plugin/packages_test.go)。
3. 使用本机 pnpm 11.19.0 和 Node 24.24.0，真实安装只含清单和声明的归档。原版、Go、TS 各自查询、安装、读条目和移除，另用课程 SDK 做 Go 安装后 TS 接手和反向交接。最初把 `--offline` 和 `--ignore-scripts` 当作通用参数，`remove` 拒绝。验证后统一改成 `--config.offline=true`、`--config.ignore-scripts=true`、`--config.ignore-pnpmfile=true`，配置查询和移除也能执行，保持同一超时。

从仓库根目录先 `npm run build`。指定已准备好的测试版 Node 可执行文件绝对路径 `DSH_TEST_PNPM_NODE` 和本机 pnpm 的 JavaScript 入口绝对路径 `DSH_TEST_PNPM_SCRIPT`。要一起核对固定原版组件，再指定 `DSH_TEST_AUTH_ROOT` 及 `DSH_TEST_AUTH_NODE`。执行 `node --test --test-name-pattern='SDK plugin (profile|host|offline|packages|plans) ' tests/contract.mjs`，本轮四项路径都指定，188 项通过。只运行日常验证时，依赖外部安装的实验按环境选择。

在 `go` 目录执行 `go vet ./internal/plugin ./cmd/dsh` 和 `go test -race -count=1 ./internal/plugin ./cmd/dsh` 通过。另交叉编译 Windows 与 Linux 的 amd64 插件测试程序。进程执行证据来自 macOS，未在其他系统执行。实验没有向远端仓库发布、安装第三方代码或修改默认用户配置。

## 插件目录、启停与模型资料，第 322–337 章

从[未安装的包](../book/322-bundlecatalog.md)走到[同一配置上的两次启动](../book/337-pluginround.md)。在 `go` 下运行 `go test -count=1 -v ./cmd/dsh -run '^TestDeep337PluginCounter$'`，只用临时配置、脚本模型和两个真实 Go 进程，核对启动清单、提及去重、停用写入和重启结果。

1. 先加[组件验收](../tests/sdk-plugin-profile.mjs)、[真实宿主对照](../tests/plugin-profile-peer.mjs)与[课程进程联测](../tests/sdk-plugin-host.mjs)。原版侧用固定版本的启动与管理组件、真实 Cordis Context 和实验用空操作模块。课程对包内声明做静态投影，不加载未知程序。
2. 实现 [Go 管理器](../go/internal/plugin/manager.go)、[版本范围](../go/internal/plugin/range.go)、[补丁编辑](../go/internal/profile/switch.go)与 [TS 管理器](../ts/plugin-profile.ts)。[Go 入口](../go/cmd/dsh/sdk_plugins.go)及 [TS 入口](../ts/sdk-plugins.ts)只在显式配置的教学控制器上接入。先验关闭时行为不变，再验跨语言双向重启、会话恢复与未知输入不回显。
3. 构建后指定原版组件与 SDK 的测试路径，执行 `node --test --test-name-pattern='SDK plugin (profile|host|plans) |SDK preset host |SDK settings host |chapter 10 SDK (project|skills) ' tests/contract.mjs`。236 项通过。插件配置含 14 组三方组件对照，课程另有目录边界与快照隔离，Go 对 npm semver 做 9,720 组版本与范围比较，SDK 两个方向共 10 项。Go 另跑 `go test -race -count=1 ./cmd/dsh ./internal/plugin ./internal/profile`。在临时副本里对 16 章的 32 个基础与进阶练习逐一检查，起点在预期断言失败，参考实现通过。

本组实验覆盖管理接口、文件和模型输入。热更新执行器、包管理器完整生命周期、任意客户端远程服务各自需要进一步证据。

## 插件的来源与构建授权，第 306–321 章

沿[店员提到的插件](../book/306-pluginmention.md)到[批准时核对整批](../book/321-builddecision.md)。从 Go 的[提及](../go/internal/plugin/reference.go)、[依赖来源](../go/internal/plugin/spec.go)、[软件源](../go/internal/plugin/source.go)、[版本](../go/internal/plugin/versions.go)和[构建策略](../go/internal/plugin/builds.go)进入，[TS 入口](../ts/plugin.ts)和[共享样例](../tests/fixtures/plugin.json)用于复核。

1. 给[合约](../tests/sdk-plugin.mjs)增加新方法，先确认空实现不能通过。原版包只提供统一入口。[测试加载器](../tests/official-component.mjs)在单独的 Node 进程检查固定包版本，在内存里给指定的模块增加具名导出，以便[组件用例](../tests/plugin-peer.mjs)调用内部函数。磁盘上的原始模块保持不变。含文件写入的场景只在临时目录里运行。
2. 指定原版组件根和对应 Node 后，在根目录执行 `npm run build` 与 `node --test --test-name-pattern='SDK plugin plans |SDK profile editor |SDK settings forms |SDK agent presets ' tests/contract.mjs`。134 项通过，插件部分 44 项，原版、Go 和 TS 共同检查 14 组行为。课程两端另验公开数据和本机路径的边界。
3. 在 `go` 目录运行 `go test -race -count=1 ./internal/plugin ./internal/profile ./internal/atomicwrite`。验证变更使用的同目录原子替换以及读写锁。16 章的基础与进阶共 32 个起点在独立副本用真实命令复做，均先在指定断言失败，再换回参考实现通过。

组件证据不包含任意外部包安装或网络审批。安装提案、构建许可和包已经运行有不同的可检查结果。

## 保留十分钟的 Go 练习验证上限

在 305 章的干净副本运行 `npm ci` 和 `npm run verify`，`cmd/learn` 在 Go 默认十分钟上限仍有独立编译尚未结束。原来的[进阶入口测试](../go/cmd/learn/deep_test.go)给每一份练习启动一次完整的 `go test -overlay`。同一包的不同函数反复编译和链接，数量随章节增加。

[测试辅助代码](../go/cmd/learn/shared_deep_test.go)按包只编译一次能安全合并的变体。要求函数体以外的字节完全相等，区间不重叠，生成的起点与实际写出的文件一致。每个用例在单独的进程中只启用自己的一处替换。导入、签名、其他声明变化时保留独立编译。读者使用的命令、源文件和作答目录没有改变。

第一次合并使第 50、56、62、68、74 章的错误起点意外通过。原因是[回环实验](../go/cmd/dsh/sdk_scenario_test.go)启动的 SDK 子进程有自己的环境，收不到测试进程的选择。保留原有环境隔离，让需要子进程的实验独立编译。复查这五章及第 80、86 章，七个起点全部在指定断言上失败。[回归测试](../go/cmd/learn/variant_test.go)另检查互相调用时不会同时替换两段函数。

在 `go` 目录运行 `go vet ./cmd/learn` 与 `go test -json -count=1 ./cmd/learn`。同一台机器上这次 165.518 秒完成，基础 305 项、进阶 291 项全部通过，其中分别有 255 和 196 项复用编译。该耗时只代表这次本机运行。单独筛选章节时仍走普通的独立验证路径。

## 代理预设与作用域，第 290–305 章

从[嵌套插件行](../book/290-presetshape.md)开始，沿 [Go 注册表](../go/internal/preset/registry.go)、[持有与切换](../go/internal/preset/binding.go)、[宿主选择](../go/cmd/dsh/sdk_presets.go)走到[日志恢复](../book/305-presetresume.md)。TypeScript 从 [Registry](../ts/preset.ts) 与 [PresetPlan](../ts/sdk-presets.ts) 进入。两端以相同[商店数据](../tests/fixtures/presets.json)独立执行。

- 原版固定安装的真实预设服务使用合成插件和临时上下文，直接测 `Shape`、`Roster`、`Invalid`、`Scope`、`Renew`、`Lease`、`Select`、`Queue`、`Projection`、`Inventory` 十组行为。双端另测服务隔离、显示和条件。入口见[组件实验](../tests/sdk-presets.mjs)和[加载器](../tests/preset-peer.mjs)。
- [教学宿主](../tests/sdk-preset-host.mjs) 有 18 个用例，覆盖两端互读、会话头与选择投影、空白和压缩分支、实时默认设置、错误预设、工作中拒绝选择、隐藏工具、文档脱敏、真实子会话、程序工具说明。先看到自定义插件参数被公开返回，再改成按结构重建。补上两种提供方同时存在的用例后，修正了委派工具名称和 TypeScript 的内部能力说明。
- 在仓库根目录运行 `npm run build`，指定 `DSH_TEST_AUTH_ROOT` 和 `DSH_TEST_AUTH_NODE` 后运行 `node --test --test-name-pattern='SDK preset host |SDK agent presets |SDK settings |SDK profile editor |SDK model host |chapter 12 .* SDK (drains|refills|reclassifies)' tests/contract.mjs`，142 项通过。`go` 目录运行 `go test -race -count=1 ./internal/preset ./cmd/dsh ./harness` 通过。临时副本的 16 章各有基础、进阶练习，32 个起点均在目标断言失败，参考实现通过。

默认生成的章节示例不调用外部服务。控制器提供本地教学接口，未将它计为原版最小 SDK 的远程接口。原版的通知、配置表达式执行、任意插件安装和跨进程保留同一代代码都不在上述结果内。

## 第 12 章的调度夹具与跨语言恢复

在第 275 章版本的全量回归中，Go 关闭十二个调用后 TS 恢复失败。15 次独立复跑均指向 `session_corrupt`。核对调用配对和时间顺序，再追到 TS 校验 `request/header` 的入口。Go 测试启动器跳过配置解析，标记已应用默认值却把两个字段留空。先在 [共享契约](../tests/contract.mjs) 补充写入端断言，再让夹具使用 `loadSDKConfig(nil)`。沿用原限时，`node --test --test-name-pattern='chapter 12 (Go|TypeScript) SDK (drains|refills|reclassifies)' tests/contract.mjs` 六项通过。

## 从表单到宿主设置，第 276–289 章

[共用数据](../tests/fixtures/settings.json) 让原版的配置编辑器和设置服务在一次性目录中启动。按 `Forms`、`Layers`、`Paths`、`Invalid`、`Conflict`、`Redact`、`Policy`、`Legacy`、`Controller` 依次核对公开视图、修改和错误。原版控制器调用真实方法，注入编辑器打开函数，没有启动系统程序。Go 从 [settings](../go/internal/settings/forms.go) 进入，TypeScript 从 [SettingsForms](../ts/settings.ts) 进入，独立处理版本和数据校验。课程另测实例生命周期、十二个并发保存者及特殊字典键。

仓库根目录运行 `npm run build` 和 `node --test --test-name-pattern='SDK settings |SDK profile editor |SDK model host ' tests/contract.mjs`。显式指定 `DSH_TEST_AUTH_ROOT` 与 `DSH_TEST_AUTH_NODE` 加入固定版组件后，82 项通过。另在 `go` 目录执行 `go test -race -count=1 ./cmd/dsh ./internal/settings ./internal/profile`。14 章各自的基础和进阶练习已在临时副本上验证起点失败及参考实现通过。

课程 `lesson-controller` 扩展在本章只挂载默认模型页，下一单元增加可选的预设设置。运行时通过正常的 profile 编辑路径写入，表单不会修改已经打开的会话。测试以回环服务接收的旧、旧、新三次请求核实。旧文件导入为显式实验，不自动处理读者目录。

## 配置编辑与会话选模，第 258–275 章

从[整层替换](../book/258-patchorder.md)到[摘要来源](../book/275-answerroute.md)。先在原版配置组件上运行同一组补丁，再给 Go 和 TS 增加文档与编辑器。共用的文件锁从文件上传索引提取。新增回归验证同进程旧清理动作不能删除后继锁，激活失败要恢复文档和原有运行状态。

[会话选模契约](../tests/sdk-default-model.mjs)先复现未接入宿主的选择错误，随后重现小窗口无法压缩、在途拒绝选模、跨提供方取错摘要连接以及连续失败后跳过最后请求头。修复时维持原来的 65536 预留，区分本步已绑定、等待使用、宿主已存和最近回答四种事实。保存失败只向标准错误写固定码。

[复跑](original-dsh.md#配置编辑与会话选模)使用独立临时配置。Go 与 TS 四种组合检查默认值与会话日志，另五种组合只交接合成配置文件。原版组件和原版控制器分别测，未把控制器的依赖替身记成完整 GUI。18 对起点与参考实现已在临时副本逐一红绿验证。`go test -race -count=1 ./internal/profile ./internal/atomicwrite ./cmd/dsh ./harness`、带竞态检测的 Go 可执行程序 12 项、阶段 01–08 的 38 项、含固定原版的定向 284 项通过。最后补充的无回答回退另在 8 项摘要回归通过。合并后的编辑与选模专项 49 项通过。阅读器核对 1122 段固定版源码和 304 个页面的本地链接。此前截至第 248 章的干净副本含 PowerShell 门禁通过全部 Go 测试与 1449 项 Node 测试。

## 官方目录和调用默认值，第 249–257 章

[自定义模型表](../examples/api-models.patch.yml)的四个原版 SDK 场景先通过，Go 与 TypeScript 合计八个初始化失败。先从插件配置分离完整目录与通用默认值，再跟进声明如何进入请求头、窗口、工具历史和实际请求。另行复现了禁用推理时的错误重试，以及无凭据、空串、空白和内部空格在初始化成功后的推理失败。

[复跑路径](original-dsh.md#官方目录与有效请求)含原版组件、真实 SDK 和独立回环端。在引入凭据分支之前，`SDK official catalog |SDK account provider |SDK directory |chapter 32 ` 共 63 项通过。加入禁用检查和九种恢复交接后，`SDK official catalog |chapter (20|21|22|29|33) ` 共 52 项通过。最后 `SDK official credentials |SDK credential |SDK official catalog ` 共 50 项通过。几次回归有交集。临时副本的 18 个练习均在目标断言失败并在修复后通过。`go test -count=1 -race ./harness ./internal/credentials ./internal/account ./internal/discovery ./cmd/dsh` 通过。未访问真实官方目录。

## 从模型目录到正在执行的账号任务，第 231–248 章

[实验路径](original-dsh.md#由目录选择到账号推理)从两层对照开始。`SDK directory` 的解析与刷新在原版先通过，课程两端原先缺失。`SDK account provider` 的基础四个场景先在原版通过，课程两端都未通过。接入授权后，再为未登录、离线、Files、退出、模型说明和三种工具投影分别补验收。指定 `DSH_TEST_AUTH_ROOT` 和 `DSH_TEST_AUTH_NODE` 后，`node --test --test-name-pattern="SDK account provider |SDK directory " tests/contract.mjs` 共 42 项通过。另一次包含第 17、20–22、29、33 阶段与宿主账号的扩展回归共 79 项通过，之后补验模型说明。凭据引用与终端隔离另有 7 项通过。

实际失败包含三种。空闲刷新清空身份后丢掉通知，加入换代后的失效通知。仅中止网络不能打断已发往宿主的提问，改为登记整个运行轮次。TS 在无更新能力时写入值为 `undefined` 的属性，重启后重复记录了上下文，改为删除属性。对照用例限制连续四次启动只写一次相同的 `request/context`。

第 231–248 章的 36 组独立与进阶练习在临时副本验证了先失败再通过。`go vet ./...` 和 14 轮 Go 竞态检查覆盖目录、浏览器授权和新增进阶练习。上一单元浏览器测试加上真实的 `NewProvider` 目录查询与撤销后另过 25 轮。隐私测试 4 项通过，包含账号、默认模型和自定义环境引用的直接赋值。

## 账号登录与退出，第 215–230 章

[从浏览器回调到本地退出](original-dsh.md#从浏览器回调到本地退出)把平台、通知和推理来源分开。[Go 实验](../go/internal/account/browser_test.go)与[共用实验](../tests/account-scenario.mjs)只用合成数据。先跑 `node --test --test-name-pattern='SDK account ' tests/contract.mjs`，原版服务通过，Go 与 TS 缺少入口。完成后再次加入订阅、身份和延迟余额，原版仍通过。给 `DSH_TEST_AUTH_ROOT` 指定含固定组件的安装目录后，账号与前一单元的凭据验收合计 15/15。Go 的浏览器回调和授权选择在 `go test -race -count=60 ./internal/account -run 'TestBrowserGrant|TestGrantSelection'` 通过。浏览器指 HTTP 回调方，未登录外部网站。

32 组独立练习与进阶覆盖均在临时副本先红后绿。Go 可编辑的宿主来源和两端授权对象意外序列化各有先失败的复现，改为只读来源和受限输出后通过。`node --test tests/privacy-test.mjs` 共 4 项，新增账号头、回调、快照和公开接口路径测试。[发布检查](publication.md)仍要求检查历史作者和已导出的实际文件。

## 单元三十三　模型凭据与授权流程

[第 205–214 章](../book/205-slotname.md)把授权来源选择、环境引用和并发授权拆开。实际 SDK 经 [Go 的模型入口](../go/cmd/dsh/sdk_images.go) 与 [TS 的 configuredModel](../ts/sdk.ts) 接受 [apiKeyEnv](../examples/model-reference.patch.yml)。只读取明确允许的环境名，另以进程内记录提供方实现提交、撤销与事件通知。宿主声明的别名必须从常规工具继承环境移除。修复前 Go 和 TS 都会把不含常见敏感词的测试别名送入终端，修复后两次真实 Bash 实验均通过。原版用于存放凭据的本地文件、同名备份及锁也加入忽略和导出检查。`node --test tests/privacy-test.mjs` 三项通过。

[组件与 SDK 实验](original-dsh.md#模型凭据与授权流程)共 11 项通过。其中原版与 TS 各运行相同的 29 路候选和授权流程实验。Go 在 `go test -race -count=24 ./internal/credentials` 中验证相同候选、24 个并发更新和取消时序。另测 Go 的 MCP 和作业包。用 `go test -v ./internal/credentials -run '^TestRoutingDemo$'` 可查看三种选择。10 份基础和 10 份进阶起点在独立临时目录完成编译、失败断言与参考实现验证。第 21 章的两个课号过滤器已排除 210 以后的用例。

## 单元三十二　会话缓存

[第 193–204 章](../book/193-rowstamp.md)从金额和标题这两个问题出发，手算列表能保证的共同进度与重放该从哪里开始。再进入 [SDK 日志](../go/cmd/dsh/sdk_projection_cache.go)，覆盖多代继承、恢复分界、四桶用量、提示段和刷盘时机。Go [缓存服务](../go/internal/projection/cache.go) 与 [TS 服务](../ts/projection-cache.ts) 各自实现。12 个基础和 12 个进阶起点均在临时副本确认编译、触发目标断言和换入参考实现后通过。第 20 章的验证命令已排除第 200 章以后的同前缀用例。

[原版组件与 SDK 对照](original-dsh.md#检查点与原版互开)在配置所有原版路径后通过 52 项。先用原版写日志和缓存，截断缓存后不发新消息就比较 14 个单元。Go 和 TS 曾在创建时少记一条普通恢复标记，现合并已经提交的修复再挂接缓存。连续分支时 TS 曾误取较早的继承标记，现按最后一处带标志的位置计算。对提示段、重试项和沙箱模式补了内部类型检查，损坏任一项会使准备阶段重算全部行。只看序号或能否打开文件都发现不了这三类问题。

在 `go` 下用 `go test -count=1 -v ./internal/projection -run '^TestBasketCheckpoint$'` 观察 7、8、8、100、8。`go test -race -count=3 ./internal/projection` 及 `go test -race -count=3 -run '^TestDeep(200|201|202|203)' ./cmd/dsh ./harness` 通过，相关包通过 `go vet`。此前第 183 章快照在全新副本执行 `npm ci && npm run verify`，含 PowerShell 的 Node 用例 1370 项通过、零跳过。该结果限当时快照。

## 单元三十一　存储服务

[第 184–192 章](../book/184-storename.md)从一个可以重启的价格表出发，接入域声明、后端路由、占名、按提交顺序通知、版本检查、两种布局、坏行处理、批量删除和关闭。Go 入口为 [NewJSON](../go/internal/storage/storage.go)，TS 为 [createStorage](../ts/storage.ts)。在 `go` 目录可用 `go test -count=1 -v ./internal/storage -run '^TestBasketDemo$'` 看到 7、8、重开 8。

[三方交接](original-dsh.md#存储服务的三方交接)用固定发行版的实际存储组件。原版与 TS 共 20 项通过。Go 开竞态检查实际读写同一套介质规定，含 27 种跨进程组合。失败回归覆盖第二项改名受阻后的复原，还有注入状态未知后让读写均失败。TS 曾在关闭旧单元第二次时放掉后继句柄的占名。`reclose` 在原版通过、TS 失败，改用共享清理结果后两端通过。隔离坏行的备份仍有原始内容，忽略规则和导出检查均排除存储目录、备份和删除暂存名。`node --test tests/privacy-test.mjs` 三项通过。

9 份基础、9 份进阶起点均在独立临时树确认目标断言失败、填回参考实现后通过。加入第 190 章后，19 章的运行命令显式排除后接数字的课号。[起点检查](../go/cmd/learn/isolated_test.go)先将每个基础起点和对应测试单独交给 Go 类型检查器。只对封闭、自包含的函数共用一次链接，逐章核对产物字节并分别运行独立进程，含依赖的起点和进阶实作仍分别使用 overlay。`go test -count=1 -v ./cmd/learn` 覆盖 192 章，143 项共用编译，49 项基础练习走独立覆盖，整包约 240 秒。上轮 183 章约 509 秒，运行负载不同，未改超时。

## 单元三十　作业观察者

[第 178–183 章](../book/178-watchoffset.md)沿同一条输出流实现互不消费的查看、两阶段保留、所有者、订阅与移除。在 `go` 目录运行 `go test -race -count=12 ./internal/jobs -run '^Test(Observer|Job|Deep176|Deep177)'`。在 macOS 上用 `go test -count=1 -v ./internal/jobs -run '^TestJobObservationDemo$'` 驱动真实子进程，两个观察者都读到完整的两路共 5 字节，模型仍有一次完整领取。6 个小练习及 6 个进阶练习在临时副本逐题检查。

[观察实验](../tests/job-observer-scenario.mjs)先在原版的实际作业、会话和作用域组件上核对正常、停止和服务退出三个分支，使用两位合成所有者。最初两端关闭后都未通知移除，修复后 [Go](../go/internal/jobs/observer_test.go) 与原版、TS 复用[同一份数据](../tests/fixtures/job-view.json)通过。原版与 TS 运行 `node --test --test-name-pattern='SDK job observer ' tests/contract.mjs` 共 6 项。另跑原版与两端作业、工作流后台和程序调用，含正常与停止两项观察对照共 121 项通过。

## 单元二十九　工作流和结构化报告

[第 164–177 章](../book/164-flowinput.md)从一张工作单进入两份询价，再从嵌套程序走到后台交付。在 `go` 目录运行 `go test -count=1 -v ./cmd/dsh -run '^TestWorkflowOrder$'`。一个真实 SDK 进程、两个真实子会话，五次回环模型请求，单价先报字符串被拒，改报整数后父会话收到一次 42。另运行 `go test -count=1 -v ./internal/workflow -run '^TestWorkflow'`，用通道验证流水线能逐项推进、忙循环受到限制、取消后等待子任务退出。

[共同验收](../tests/sdk-workflow.mjs)以原版为一端。新接入时先定位模型选择遗漏、完成通知已领取结果、程序内工具失去结构、提交后的写入和无效规则消耗总额。补丁装载后执行 `node --test --test-name-pattern='SDK workflow ' tests/contract.mjs`。设置原版入口时原版、Go 与 TypeScript 各 30 个独立场景，加上 9 个完成后 V4 写读组合，共 99 项通过。运行中任务和脚本环境不持久化。

在临时副本逐个生成 14 个单函数起点和 14 个真实函数覆盖练习，全部在目标断言上先失败再通过。第 166 章暴露生成器把主版本号当成包名，新增具名和版本路径保留测试。带 `-race` 的子进程在关闭后默认多停留约一秒，分段复测关闭回执至退出为 1024 毫秒，取消检测器退出等待后为 18 毫秒。仅在回环测试子进程设置 `GORACE=atexit_sleep_ms=0`，沿用 10 秒上限，联合检测通过。

## 单元二十八　程序化工具调用

[152–163 章](../book/152-ptcroot.md)用两个文件的总价连接公开工具、声明、作用域、快照、队列、展示和恢复。`cd go` 后运行 `go test -count=1 -v ./cmd/dsh -run '^TestProgramBoundary$'`，使用临时工作区、Go 子进程和回环模型。模型发一次 `total`，两个子编号各有一次起止，下一次模型请求只看见 42。每章的小练习和进阶练习分别在临时副本验证目标断言先失败，补回参考实现后通过。

[共享验收](../tests/sdk-ptc.mjs)先记录原版结果。课程起初没有这组插件，接入后发现在输出被截断时两端都不能恢复子记录，九种写读组合只有原版读取的三项通过。修复子事件筛选与多块结果校验后九种全部通过。随后对照保留变量与默认时长，修正额度拒绝误清空环境、降低上限误拒绝启动。最终 `SDK PTC` 50 项通过，含三端各 13 个共同场景、九种恢复和两个课程隔离测试。`go test -race` 覆盖 Go 的解释器、工具批次和 SDK 对应验证。测试只使用预设文件和回环服务。

语法和执行使用两套独立实现。Go 用 esbuild、语法树和 qjs，TS 用 TypeScript 和 QuickJS 工作线程。课程不开放程序直接读取本机环境、导入宿主模块或申请提权。命令、网络、文件能力仍取决于显式允许的工具，运行前要检查配置。

## 单元二十七　会话导出

[143–151 章](../book/143-viewblocks.md)新增独立的 [Go 导出器](../go/cmd/export/main.go) 和 [TS 导出器](../ts/export-cli.ts)。读者先用同一个 `--demo` 观察笔记省去反馈而 ZIP 留下反馈，再做可见块、乱序工具、围栏、参数、HEAD、存储边界、子树、附件和流中断。九章的独立和进阶练习分别在空练习目录验证目标断言失败与补全通过。第 15 章的测试选择已经排除三位章号。

[导出契约](../tests/session-export.mjs)先用[固定版原版插件](../tests/export-official.mjs)和回环 HTTP 取行为。实现前课程缺入口。进一步用数字键与重复键复现 Go 格式化差异，再用空格接制表符复现两端的缩进差异，原版通过而两端失败。修复后会话查询和导出联合 135 项通过。最后增加写盘期间取消和响应中断，对照两端的失败位置，修复后单独复跑导出 49 项通过。含三种 SDK 写入与三种导出器交叉读取图片的九项。Go 同步覆盖 [写盘、中断和尾部校验](../go/internal/sessionexport/stream_test.go)。没有使用个人会话、真实浏览器登录或外部存储。

本机用 `go run ./cmd/export --demo --out "$demo/notes.md"` 和 `go run ./cmd/export --demo --format zip --out "$demo/raw.zip"` 核对正文、文件权限和解压结果。第二次写相同路径被拒绝。加上 ZIP、会话日志及附件目录的提交检查，原始导出始终留在课程源码以外。

## 第 137–142 章　同一行文字，两个调用者

[原始行](../book/137-slashline.md)先在进程内目录按作用域查找，SDK 还要核对内建身份、参数形状与图片。目标、计划、权限和压缩继续修改已有会话状态。[反馈](../book/141-feedback.md)经本地命令或表单写入独立事件。宿主导出命令只发下载请求。[回执](../book/142-cmdreceipt.md)不借用 SDK 的异步通知。

从 `go` 运行 `go test -v -count=1 ./cmd/dsh -run '^TestCommandBoundary$'`。同一行在宿主落三条事件，模型请求为零。改走 SDK 查询，模型请求为一，反馈数没有增加。第 137 到 142 章的六份独立练习和六份实作均在副本中验证过起点断言失败和参考实现通过。第 14 章测试表达式已排除三位章号。

先跑 [SDK commands](../tests/sdk-commands.mjs) 的初始 12 项，原版 2 项通过，课程两端各 5 项失败。补实现后再加入作用域、图片、权限和重开场景。最终 26 项通过，其中 3 项直接以原版为主体，6 项为宿主写档后交给三端 SDK 的组合。Go 的 `-race` 进程另过 10 项。抽出[固定版加载器](../tests/official-component.mjs)后复跑原版查询组件 24 项。旧版 SDK 目标、计划、权限和压缩的定向回归与初版命令用例合跑 56 项通过。

[上一批](../book/130-pagebound.md)之后的干净副本执行 `npm ci && npm run verify`，Go 全部包及 1184 项 Node 检查通过。这个计数覆盖至第 130 章。

## 第 131–136 章　终端什么时候能接收下一条命令

[第 131 章](../book/131-shellscope.md)从同一条单价命令比较独立进程和持久工具。[第 133 章](../book/133-readyproof.md)保存了回车被行规程改写的故障顺序。Go 和 TS 在默认的 macOS 与 Linux 交互入口先观察输入模式，再验证真正的提示信号。所有观察共用同一启动截止时间。

- [三端实验](original-dsh.md#同一单价与两个进程)包含原版、Go、TS 各 13 项，另有课程端各 2 项历史保护检查及 1 项 TS 路径选择检查。Go 同一顺序由 `TestCandidateOrder` 另验。macOS 使用 PowerShell 7.7.1，模型为回环夹具。初版 TS 连续重启 6 轮中失败 4 轮，修复后 6 轮全过。课程端单项仍为 10 秒。
- 原版静默命令到期时有两条路径。若恰逢轮询间隙，下一轮发送直接报 `PTY send aborted before write`。对照 6 次持续进度的输入，都保留了部分输出。把静默时只执行一次与发送中超时后重置分成两题，工具的 2,200 毫秒限时不变。
- 6 章共 12 个练习在临时副本验过预期失败和补全成功。`node --test tests/course.mjs`、`go test -count=1 ./cmd/book ./internal/pwsh ./cmd/dsh` 和 `npm run compare:book` 分别检查入口、代码和原版引用。
- Go 使用现有 `x/sys/windows` 创建 ConPTY，将暂停的进程先加入作业对象再恢复。Windows amd64、arm64 和 Linux amd64 交叉构建通过，Windows amd64 另验 `go vet ./cmd/dsh`。这些平台未取得真实交互证据。
- 共用终端调整后，运行 `^chapter (4[0-9]|5[0-4]) |chapter 10 SDK jobs |SDK PowerShell `，当时共 205 项通过。其中 100 项涉及既有命令、终端和审批，72 项覆盖独立作业及交接，33 项是首批 PowerShell 对照。阅读器逐一复核 136 章默认示例的 555 步，并在 4 种宽度验证新增的 20 个输入分支。

## 第 85 章复核　通知进入哪一个回合

旧夹具用固定 200 毫秒猜测模型已经答完。第 119 章快照的全量验证里，TS 观测到三次请求。用回环回复和文件信号独立控制顺序，原版、Go、TS 在当前回复结束前收到通知时均为一回合三步骤，空闲后收到均为一回合两步骤。将两种顺序一起写进[第 85 章](../book/85-jobnotice.md)，保持现有限时，`SDK jobs .*quiet completion` 三端九项通过。

## 第 120–130 章　从只读会话到全文检索

[六行实验](../book/120-twosources.md)由 `go run ./cmd/query --demo` 起步。先区分临时快照与磁盘身份，再补出中断回执、查家谱和直接替换，最后做一次真正的 SQLite 词项搜索。代码在 [Go 查询服务](../go/internal/sessionquery/service.go) 和 [TS 查询服务](../ts/query-service.ts)。[入口与边界](protocol.md#会话查询的本地入口)说明显式目录和输出数据范围。

- [三端实验](original-dsh.md#找回被摘要遮住的报价)共 87 项通过。原版查询器 24、Go 30、TS 30，另有三端缺少查询服务时的工具回归各 1 项。
- `go test -race ./internal/sessionquery` 和带竞态检测的 Go 查询器 30 项通过。查询、在线来源的变更与关闭串行化。翻页取决于请求与相关语料的版本。
- 11 章各有独立起点和真实函数练习。在临时副本验证 22 次预期失败与参考实现通过。Go 与 TS 各运行 14 个示例请求，比对除每实例游标外的结果。`node --test tests/course.mjs`、`go test ./cmd/book` 与 `npm run compare:book` 核对入口和固定引用。
- 新增 SQLite 日志、共享内存和三位数练习目录的提交保护。[本地隐私检查](../tests/privacy.mjs)覆盖误入版本库的派生文件。

## 第 114–119 章　多层任务树

- 首次三端测试 27 项，原版自身 7 项通过，另外 20 项失败。此前子会话根本没有装入派活工具。分开配置深度与身份验证，工具达到上限时返回 `DEPTH_EXCEEDED`。用同名分支、共享名额、故障隔离和压缩日志验证。
- 分叉再分叉的独立复现中，9 种交接原先只有原版自己通过。根因是复制完成历史也复制了父身份。接管只使用继承边界之后的身份。日志投递还有两个独立问题，普通重开覆盖继承计数，Go 在压力估算时重读头部又清零。用两次模型请求对照同一分支的物理行，修复后计数一致。
- 带竞态检测的 Go 程序跑 `SDK nested ` 及 Go 的 `SDK spawn`、`SDK family` 和 `SDK controls`，共 89 项通过，其中[任务树实验](../tests/sdk-nested.mjs) 60 项。`go test -race -count=3 ./cmd/dsh -run 'TestNested|TestChild|TestSDK.*(Control|Spawn|Subagent)|TestDeep36'` 通过。另把新建与重开共用的容量判断抽成第 116 章练习，六章的 12 份独立练习在临时副本验证起点及参考答案。`compare:book` 核对 629 段原版摘录。

## 第 110–113 章　逐批交付会话事件

- 首轮 38 个用例中，原版单端的 8 项通过，涉及 Go 或 TS 的 30 项失败。补上请求扩展、授权、确认和恢复。增加两种授权互斥、模块关闭和并发请求场景。独立提取测试文件时漏导入回环应答函数，三个进程都停在同一条 `release` 语句。修复导入后，用同一个带竞态检测的 Go 程序复跑[全部 48 项](../tests/sdk-delivery.mjs)通过，包括 9 种交接。没有把日志交给公网服务。
- `go test -race ./internal/delivery ./learn -run '^Test(Deep)?11[0-3]'`、`go vet ./internal/delivery ./cmd/dsh`、`go test -count=1 ./cmd/book ./harness ./internal/delivery` 通过。四章各两种练习在临时副本验证起点与参考实现。第 11 章的正则现在显式排除第 110 章。`compare:book` 逐字核对固定版本的 610 段摘录。
- 第 97 章完成后，在干净归档运行 `npm ci` 和 `npm run verify`，967 项 Node 测试全部通过，Go 全量通过。这条记录不覆盖之后的章节。

## 第 106–109 章　从首条输入到会话标题

- 首轮 21 项本地标题与恢复用例先通过 7 项，另 14 项失败。第二轮标题模型的 7 个场景在原版都通过，Go 和 TS 共 14 个用例在加载插件时失败。接入后发现另一个边界，字节预算放不下首个汉字仍可请求模型。两端过去把本地渲染失败当成输入不合格。改为一次性选取输入，分别决定本地标题与可选模型任务。
- [三方契约](../tests/sdk-title.mjs) 57 项通过。每一种实现都分别重开过另外两种及自己的日志，既验证本地标题也验证二次生成的标题。初次重开误把未重复通知当成历史丢失，现同时检查订阅和文件。用显式悬挂的辅助响应验证主对话继续，关闭时检验回环连接被撤销。
- `go test -race -count=3 ./internal/title`、`go test -count=1 ./cmd/book` 和 `node --test tests/course.mjs` 通过。第 106–109 章的 8 组练习均在临时目录确认起点命中目标断言，补入参考实现后通过。固定版本的 598 段源码摘录经 `compare:book` 逐字核对。

## 第 98–105 章　给报价附上网页证据

- 第一轮分开运行相同的 14 项原版场景和两端各 16 项场景。原版通过 14 项，Go 与 TS 的 32 项在缺少插件时失败。加入五个插件入口后分别通过。新增无表头表格、代码块、删除线和文字转义用例，先复现 Go 同原版及 TS 的差异，再更新 Go 渲染器。
- [网页契约](../tests/sdk-web.mjs)使用进程内回环网页、模拟搜索服务和脚本模型。`go build -race -o <临时目录>/dsh ./cmd/dsh` 后通过 `DSH_TEST_GO_BIN` 选择它。固定原版、Go 和 TS 的 81 项全部通过，其中 9 项交接核对旧网页无需重访。没有使用公网搜索或真实搜索凭据。
- `go test -race -count=20 ./internal/web` 和 `go vet ./internal/web` 通过。第 98–105 章在临时副本生成 8 个独立练习和 8 个进阶练习，分别确认起点命中目标断言、替换为参考实现后通过。第 10 章另有回归测试，避免 `-run '^Test10'` 同时选中第 100 章。
- 在旧快照同时运行两套编译与练习测试时出现第 16、18、21 章四项超时。相同快照单独复跑三轮共 12 次通过。修复第 88 章后，在独立的一套完整验证中 `go test ./...` 通过，未放宽交互时限。

## 第 90–97 章　把一个外部服务接到 Agent

- 第一批 30 个 SDK 场景中，原版自身通过 8 项，涉及 Go 或 TS 的 22 项都在读取配置时失败。加入按服务独立的连接和目录、按 Agent 隔离的加载集合以及逐步重建的工具快照。补了缺失工具的原生 `UNKNOWN_TOOL` 错误，基础练习仍可观察 `unknown_tool`。
- [三端对照](original-dsh.md#一次外部报价怎样进入会话)完成 90 项，使用带竞态检测的 Go 进程又跑通同一组。直接用回环 HTTP 验证协商、JSON、SSE 和拒绝会话的状态码，标准流用安装在本机的 Node。测试不依赖真实账户和公网服务。未验证远端部署、OAuth、任意配置热替换和所有媒体组合。
- `go test -race -count=3 ./internal/mcp` 覆盖倒序回复、取消清理、禁止跳转、拒绝外部 Schema 导入和八章的进阶断言。16 组练习都在独立临时副本验证目标失败与参考答案通过。阅读器的 38 组输入在 4 种宽度检查最终结果与步骤。原版对照位置以固定提交逐条核对。
- 上一版干净副本 `npm run verify` 中 905 项通过，第 12 阶段首个 Go 调度用例触发 10 秒限时。它把上限 15 秒的首次编译放进了执行计时。给所需准备工作额外注入 10.2 秒，旧版超时，新版通过。现用 `beforeEach` 提前准备，仅编译成功才记住路径，实际调度仍限 10 秒。独立的 6 个调度场景与三端缺失工具诊断均通过。

## 第 88 章　让未完成的起点也能干净退出

`go test -run '^TestDeepOverlay$/^88$' -count=12 ./cmd/learn` 能单独复现。起点的 `tick` 留空，`Fatal` 跳过显式关闭，`synctest` 又报告残留的周期协程。测试在创建作用域后立即登记清理。相同起点在独立测试二进制里连续执行 600 次，得到 600 次预期断言，没有死锁。生成器检查通过 12 次，`go test -count=100 ./internal/timer` 通过。

## 第 87–89 章　截止时间归谁管

- [搜索的两种装配](original-dsh.md#预算谁来执行)先在原版 3 项通过、两端 6 项失败。调整为执行策略读已解析工具的预算。三方 9 项通过，原有两个 400 毫秒搜索进程场景保留原限时并装入相同策略。测试覆盖超时归属、后续调用、普通错误和无策略的同一份预算。
- 从原版固定提交取出 `vendor/timer/src/index.ts` 的实现，提供最小的作用域和可控时钟。`npm run compare:timers -- "$DSH_UPSTREAM"` 共 6 项通过。Go 用相同时间序列，`go test -race -count=20 ./internal/timer ./harness -run '^TestDeep8[789]'` 通过。首次竞态检查发现测试回调共享切片，改由互斥锁保护的记录器收集。三章的独立和进阶起点分别在临时副本验证过目标失败再通过。
- [第 87 章](../book/87-toolclock.md)滑块与第 47 章字节预算分开命名。Chromium 在三种宽度上以键盘操作 84 次并切回旧实验。第 87–89 章的 13 组预设另在 4 种宽度检查。
- 一次干净副本验证与另一份全书练习编译重叠时，`TestDeep62LocateBeforeEditing` 在首次搜索处超时。同一副本独跑 3 次通过。复制相同可执行文件后，四次冷启动各约 1.1–2.0 秒，随后各约 12–34 毫秒。现在先对实际要使用的程序执行 `--version`，随后仍在 10 秒以内完成整个 SDK 场景。新副本的 `cmd/dsh` 已通过。这个对照说明首次启动有额外成本，无法仅凭这批数据把整次延迟全归到它。

## 第 81–86 章　独立命令的生命期

先运行[同题实验](original-dsh.md#一条命令只有一次启动)。起点不接受独立命令配置。补完登记、前后台与三个控制工具后，8 字节预算的两次输出在两个课程端都多出了旧块的尾巴。调整为分别采样、先丢整块和最后排空。第二次差异来自溢出文件，文件权限已受限，所在目录却与其他临时文件共享。现在每个溢出流单独进入受限目录。

- 三方 `SDK jobs` 共 69 项通过。每端各 20 项行为，另有原版、Go、TS 两两互开共 9 项。用带竞态检测的 Go 可执行文件跑过 23 项，其中包括 3 个由 Go 写入的交接方向。
- 在 `go` 运行 `go test -count=1 -race ./internal/jobs ./cmd/dsh -run '^TestDeep8[1-6]'`。在临时副本分别运行 `-solo` 与 `-deep` 的 12 个起点，确认编译成功、目标断言失败、补回参考实现再通过。[第 82 章](../book/82-handoff.md)额外记录副作用次数。
- 这组测试使用本地进程与回环模型。[命令配置](../examples/jobs.patch.yml)显式替换持久 Bash。在 Windows 不运行这一组 POSIX 实验。

## 练习起点的验证

每章在独立临时目录生成起点，仍然要求编译成功、自己的断言失败并保留读者已有内容。`go test -count=1 ./learn ./cmd/learn ./cmd/book ./cmd/repair` 在两个起点测试都采用最多三个并发构建后通过。章节号匹配在数字边界结束，避免第 10 章的测试筛选误中第 100 章。原版引用检查和目录排序也能识别两位以上的章号。

## 第 75–80 章　共享任务板与并发认领

起点是两人用同一版本认领。原版只允许一人成功，两端当时不接受团队配置。先保留这个失败，再按[六章](../book/75-teamflag.md)接入根会话事件、八个更新动作、候选图校验、提醒和分页。最终回到 SDK 锁内确认成员和提交。与个人清单分别投影。

[固定发行包与两端的共享实验](original-dsh.md#共享任务板与并发认领)通过 60 项，其中有 9 种写入后重开组合。额外用竞态构建的 Go 可执行文件跑过 17 项本端场景。`cd go && go test -race ./internal/team ./internal/toolinput ./cmd/dsh ./learn -run '^Test(Deep)?(7[5-9]|80)'` 覆盖新练习，单独执行 `go test ./internal/team ./internal/toolinput` 检查存储失败和工具参数。临时副本中 6 份独立练习和 6 份覆盖练习都能先在目标断言上失败，恢复参考实现后通过。未发起外部模型请求。

阅读器先暴露出目录有章节、选择框里却没有实验的差异。现在两者都从章节目录生成。`TestScenarioMenuMatchesChapters` 改动前准确报出遗漏的六章。用 Chromium 核对 80 章默认演示的 369 个步骤和 491 段原版摘录。新增 24 种条件在 320、375、1120、1440 像素下分别切换，检查末步回执、窄屏宽度和源码对照。

## 第 24 章补实验　在线分支

最初两端都拒绝 [fork 配置](../examples/fork.patch.yml)。先让原版通过，再补 Go 和 TS 的注册、已结束前缀、身份刷新、归属验证和续接。按[复跑步骤](original-dsh.md#在线分支的三方实验)验证三端 18 项。`cd go && go test -race -count=1 ./cmd/dsh -run '^(TestDeep24|TestChildFork)'` 通过。教材仍保留第 24 章从空白启动的基础练习。双端委派、控制、子会话权限和分支定向 64 项通过。第 37 章单独创建时间线而不装配运行时，任务清单观察器需在缺少运行时时跳过，修复后重跑 `go test -count=1 ./cmd/dsh ./cmd/book` 通过。

## 第 69–74 章　清单是快照，连续调用另计

[教材](../book/69-checklist.md)从一张要整体替换的任务清单出发，[最后一题](../go/cmd/dsh/deep74_test.go)在两个独立进程里检查七份真实出站请求。第 4 次同时有重复调用和任务提醒。最终回复也会计数，恢复后第 6、7 次分别收到任务和重复提醒。

- [三端对照](original-dsh.md#一张清单和两种提醒)第一组 36 项中涉及课程端的 26 项失败。随后发现并修正多条结构错误只上报首条的差异。最终 `SDK todo` 56 项通过，包含 9 个交接方向、写后拦截、压缩后恢复和分离插件。两个需要六份请求的例子声明 `DSH_MAX_ROUNDS=6`，未修改默认四轮，也没有调整测试限时。
- `go test -count=1 -race ./internal/progress ./cmd/dsh -run '^TestDeep(69|7[0-4])'` 和带竞态检测的 Go SDK 定向 17 项通过。临时副本逐个检查 12 份起始练习均触发预期断言，正确实现均通过。`npm run compare:book` 逐字核对 99 个上游文件、465 段原版源码。课程提供事件重放和逐步演示，未对原版宿主 GUI 做一致性声明。

## 第 63–68 章　把长结果保留下来，再把它读回来

[课程](../book/63-locator.md)从同名结果互相覆盖讲起，最后在[两次进程与五份模型请求](../go/cmd/dsh/deep68_test.go)之间修改源文件。[Go](../go/internal/spill/store.go) 与 [TS](../ts/spill-store.ts) 独立实现可选的本地存储。搜索页和通用预览都在结果获准之后处理。若保存失败，模型仍能使用原来的信息。

- [同题复跑](original-dsh.md#超长结果如何保存和回读)从第一轮两个原版场景通过、四个课程场景失败开始，扩到 50 项全部通过，含 9 个跨进程读写组合、写后拒绝、混排文本和附件恢复。定位并修复带密度块的示例 PNG 被额外转码的问题。对实际附件的验证覆盖固定 PNG 与指定路由。清理范围见[协议](protocol.md#sdk-分页与长结果)。
- `go test -race -count=1 ./internal/spill ./cmd/dsh -run '^TestDeep6[3-8]'` 及竞态检测版 Go SDK 的 16 项定向检查通过。临时目录逐个验证 12 份练习先失败再修好。`npm run check:course` 44 项通过，`npm run compare:book` 核对 94 个原版文件及 433 段离线摘录。阅读器只在内存里模拟清理和保存。

## 2026-12-26 · 查找代码与编辑证据

[57–62 章](../book/57-argv.md)从 `argv`、进程退出、结构化记录走到采样、卡片和盲写保护。[搜索配置](../examples/search.patch.yml)显式启用工具。Go 的 [internal/search](../go/internal/search/args.go) 和 [TS](../ts/sdk-search.ts) 独立运行 ripgrep。对照使用 `@vscode/ripgrep@1.18.0` 对应平台的程序，真实调用不依赖 shell 解析。

- [SDK 复跑](original-dsh.md#找出总价函数) 从最早 44 项中的 32 项失败开始。接入工具后又定位了 Go 模型参数顺序和 U+2028、U+2029 字节数差异。最终 54 项通过，含 9 种互开、课程端附加的宿主路径和进程故障用例。课程拒绝显式越界路径，不承诺完整系统沙箱。
- `go test -race -count=1 ./internal/search ./cmd/dsh -run '^TestDeep(5[789]|6[012])'` 通过。`go build -race` 的命令行检查先暴露测试辅助程序首次启动耗时波动。在本机 5 轮对照中，新写的程序有 16/20 次本应立即结束的调用超过 400 ms，同一文件重跑为 0/20。单独检查测试程序可用性，保持工具 400 ms 和整项 10 s，连续 5 次复测和 18 项 Go 命令行测试通过。
- [可选的 Kimi 检查](../tests/search-live.mjs) 通过本机 Magpie 使用 Kimi K3.1 Pro。固定 SDK 启动 Go、TS 和原版，每端四次请求，`glob → grep → read` 得出 `TOTAL=10`。写入由 [六请求 Go 实验](../go/cmd/dsh/deep62_test.go)以独立回环服务核对。实验项目没有真实用户文件。
- 两层共 12 个练习在干净练习树先按预期失败再通过。`npm run check:course` 44 项、文字检查 6 项和阅读器 Go 测试通过。浏览器在 4 种宽度实测 29 个条件，共 116 次。另核对 62 章 304 个默认步骤、334 条导读的两种入口、90 页和 401 段原版摘录。

## 2026-12-26 · 技能目录、调用和更新

[51–56 章](../book/51-front.md)从一份 `SKILL.md` 走到两次启动、三回合、八份模型请求。[课程补丁](../examples/skills.patch.yml)显式装入 `skill`、`skill-filesystem`、`tool-skill`，同时启用项目说明和文件观察。Go 在 [internal/skills](../go/internal/skills/registry.go) 建立本地索引、复核选中位置和权限，[SDK 层](../go/cmd/dsh/sdk_skills.go) 决定发布与点名。[独立 TS 实现](../ts/sdk-skills.ts) 共享输入和事件协议。

- 先用 [SDK 契约](../tests/sdk-skills.mjs) 复现。最早 30 项中只有不涉及 Go 和 TS 的 8 项通过。补上两端后另查到三处边界。关掉监听后定义改名，旧名失败仍须失效索引。后置钩子拦截回执时需要以写入成功为准。课程限制工具可见性时也要停掉目录和直接加载。用[三端重跑方法](original-dsh.md#技能目录和正文何时进入请求)得到 56 项通过，包括 9 种交接、2 项课程限制。原版使用固定发行包和真实钩子进程，模型走回环 HTTP。
- 在 `go` 下运行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep56'` 检查八份请求。`go test -race` 跑技能、项目和相邻 SDK 测试。另用 `go build -race` 构建 CLI，Go 侧 18 项技能契约通过。重扫不等同于原版文件系统监听。未装入动态、网络和上游技能提供者。
- 12 个基础与进阶练习在隔离副本先编译、按预期失败，再换参考实现逐项通过。练习生成器修复了命名导入被误删的问题。阅读器增加 25 个输入变化，配置入口单独允许，长路径换行修复。4 个宽度共 100 次操作通过。全书 56 章 280 个默认步骤、305 条导读两种入口、84 页与 372 个不重复原版片段均已在浏览器检查。

## 2026-12-26 · 项目说明从第一次出现到下一次重建

[第 45 章](../book/45-roots.md)到[第 50 章](../book/50-visible.md)从“该读哪个目录”走到“重启后模型还看得见什么”。[Go 运行时](../go/internal/instructions/compose.go)和 [TS 运行时](../ts/sdk-instructions.ts)分开实现。[配置](../examples/instructions.patch.yml)在最小 SDK 上启用只读工具、说明和手动压缩，默认保持关闭。

- [共享验收](../tests/sdk-instructions.mjs)先在四个场景观察原版成功、课程两端八项失败。后来加入手动压缩，补齐 `command-compact` 配置入口。[三端复现步骤](original-dsh.md#项目说明怎样进入下一步)跑通 8 个场景 × 3 个实现与 9 种交接。三端合计 33 项。原版进程用本机固定发行包，模型只接回环 HTTP。
- 小实验和运行时实验分别有 6 份。从临时副本起步，12 个错误起点都编译成功并触发对应测试，补好后通过。第 46 章曾因两个地方各自合组而无法暴露错误，现由 `group` 一个函数决定。用 `go test -v -count=1 ./cmd/dsh -run '^TestDeep50'` 直接看两进程、四回合、五请求。
- `go test -race` 检查 Go 加载器和进阶练习。另用 `go build -race` 的 SDK 跑 Go 侧 9 项契约。`npm run check:course` 44 项通过。`compare:surface` 和 `compare:book` 均核对固定提交。原版的异步投影合并次数、版本缓存和所有远端提供方未覆盖。
- 浏览器发现表格对齐生成的内联样式被阅读器阻止。现由 Markdown 渲染器输出对齐属性，外部样式表渲染，`TestPublishedLinks` 会拦住再次出现的内联样式。50 章 252 个默认步骤，以及新六章的 23 个选项在 4 个屏幕宽度下均已操作。另检查 78 页、275 条导读的两处入口和 77 个文件中的 344 段原版节选，浏览器没有报告页面错误。

## 2026-12-26 · 从工具审批走到下一次模型请求

[39–44 章](../book/39-verdict.md)加入 `SessionStart`、`UserPromptSubmit`、`PostToolUse`、`Stop`、`SubagentStart`、`SubagentStop`，复用已有 `PreToolUse` 命令桥。由 [Go](../go/cmd/dsh/sdk_turn_hooks.go) 和 [TS](../ts/sdk-approval.ts) 分别处理加载、合并和投递。两端均只从显式配置读取命令。

先复现四个官方通过、两端缺失的后置实验。再测试打开会话和转入下一步。修复过程中又遇到三处失败。等待检查后才发生的取消曾被漏掉，结果被误记成功。第二条日志追加失败时本不该交付的提示已进入切片。停止检查在最后一轮被跳过，持续拒绝被误判为成功。现在分别在发布前检查取消、提交成功后才收集提示、预算末尾明确报告 `round_limit`。[三方复跑命令](original-dsh.md#命令检查怎样影响工具和回合)标明保证范围。

- 六章各一份小练习和运行时练习。独立目录十二次从可编译的失败起点做到通过。`go test -v -count=1 ./cmd/dsh -run '^TestReviewBoundary$'` 核对三步、一个回合与七次回合内检查。
- 62 项定向验收通过，含官方进程、Go、TS 和课程的预算保护。另跑官方程序的 4 项审批检查、带竞态检测的 Go SDK 的 14 项检查和 Go 包的定向 `-race`，全部通过。定向检查相互重叠，不能相加当成功能数。
- `go vet ./...`、`node --test tests/course.mjs`、`compare:book` 通过。浏览器走过 44 章共 229 个默认步骤，验证 245 条导读的两处显示、314 段原版源码、20 种新输入在四种宽度下的结果。第 33–38 章的干净副本全量验证已通过 612 项。

## 2026-12-26 · 在父子会话之间交接

[33–38 章](../book/33-relay.md)从「收到回执」一直追到「另一个进程能接手」。先让原版、Go 和 TS 读取同一批截断位置。初版课程在第二次打开时无法复原某些认领、已开步和部分输入。现在由 [sdk_recover.go](../go/cmd/dsh/sdk_recover.go) 和 [sdk-recover.ts](../ts/sdk-recover.ts) 分别识别发起回合的单条输入和步骤前认领的有序批次。开步前可归还整批，开步后按日志里的实际输入恢复。

孩子可用显式装配的项目工具。每个会话有自己的观察记录，文件锁按项目共享。真实文件已经写出但工具结果丢失时，恢复器报告结果未知，下一次应先检查磁盘。委派时保存权限来源，重开子档仍能核对身份。[三方故障实验](original-dsh.md#进程退出时的交接)的 `SDK (recovery|family)` 合计 69 项通过，含真实进程中止、跨实现恢复、竞争和委派。原版异步批量落盘可能晚于回执，父子日志之间也没有共同事务。详见[差距清单](go-gaps.md)。

在 `go` 目录执行 `go test -v -count=1 ./cmd/dsh -run '^TestRelayRecovery$'`。它单独检验竞争、接手、只投递一次和不重派。另有 `go vet ./...`、六章及三个流程的定向 `-race`、六个小练习与六个运行时练习逐一从失败做到通过。阅读器核对 38 章、217 条导读在两处的对应关系、287 段原版源码。新增 20 种输入在四种屏幕宽度上复做了 80 次。此前第 26–32 章提交的干净副本完成 `npm ci && npm run verify`，576 项通过。

## 2026-12-26 · 让 Go Agent 修改真实项目里的文件

新增的 [26–32 章](../book/26-page.md)从一次读取到部分提交。文件工具由 SDK 配置显式打开。最小配置不增加文本修改能力。先让[共享脚本](../tests/contract.mjs)向三个程序发送相同请求。原版能实际读写文件，旧课程的内存工作台没有提供这套 SDK 行为。把差异拆到以下入口。

| 先看什么故障 | Go 实现及原版对照 | 验收时实际检查什么 |
| --- | --- | --- |
| [26](../book/26-page.md) 窗口少交了一行 | [BuildWindow](../go/internal/project/window.go) 对照 `consumeLine` 和 `formatReadOutput` | 正文 48 与 47 字节，流式逐字节输入，页外坏字节，下一次偏移 |
| [27](../book/27-literal.md) 两个命中只想改一个 | [Replace](../go/internal/project/mutation.go) 和 [Hunks](../go/internal/project/diff.go) 对照 `applyLiteralEdit` 和 `computeHunkDiffs` | 歧义拒绝、美元符号、分隔 2,000 行仍有两段差异。超密集文本单独限定内存开销 |
| [28](../book/28-publish.md) 两个写者同时创建 | [publishWithMode](../go/internal/project/mutation.go) 对照 `writeFileAtomic` | 写入中断没有目标，第二次创建不能挤掉第一个文件，替换后旧句柄仍读旧内容 |
| [29](../book/29-observe.md) 从未读、已读缺席和版本变化 | [guard](../go/internal/project/mutation.go) 对照 `ObservedStateGate` 和 `versionOf` | 等长改写加还原修改时间，旧实现误放行。增加状态变化时间，在临时名字移除后再记版本。另验目录上级被换成链接 |
| [30](../book/30-match.md) 错选近似候选 | [seek](../go/internal/project/patch_match.go) 对照 `seekSequence` | 先精确再放宽、末尾锚点、补丁行号、旧坐标上多段编辑 |
| [31](../book/31-preview.md) 第二项失败，第一项泄漏 | [simulate](../go/internal/project/patch_plan.go) 对照 `preflightPatch` | 有拒绝时不写文件、目录或观察记录。两次更新相同路径，后一项能读到前一项的草稿 |
| [32](../book/32-commit.md) 第一项成功，第二项提交失败 | [commit](../go/internal/project/patch_commit.go) 对照 `commitPatch` 和 `patchToolValue` | 已完成项保留，未执行项不存在。比对模型正文、SDK 差异、错误标志和实际目录 |

[三方实验](original-dsh.md#真实文件的三方对照)使用固定官方发行版。TS 由 [ProjectFiles](../ts/project-files.ts) 和 [runPatch](../ts/project-patch.ts) 独立实现。覆盖 3 × 3 的冷恢复和单次审批。两条脚本任务分别经 `go run ./cmd/clinic` 与 `go run ./cmd/clinic -patch` 验证。添加 `-live` 又在 Magpie 的 Kimi K3.1 Pro 上各实测一次，均在六轮内按证据重读并修复。只向模型开放合成文件的读和一种修改动作。[SDK 子进程实验](../go/cmd/dsh/sdk_project_flow_test.go)额外创建验收记录，有六次工具结果，需七轮预算。未改默认轮数或工具超时。

干净副本暴露了 `TestProjectRepair` 的第一次读取失败。macOS 的临时目录含有链接。此前 V4 会话头沿用了入口路径，安全检查却期待物理路径。先加三方[目录回归](original-dsh.md#首次进入项目时固定哪条路径)，官方程序通过，两端拒绝。修复建档顺序后 3 个入口实验和 2 个运行中换链接的拒绝实验都通过，`TestProjectRepair` 重新得到预期六个结果。

在独立练习目录逐章运行 `go run ./cmd/learn NN` 和 `-deep NN`。七章共 14 个起点都能编译并触发本章失败，换回解答后全部通过。`go vet ./...`、文件工具和修复命令的定向 `-race`、`npm run check:course` 的 44 项检查已通过。`compare:surface` 逐项比对清单，`compare:book` 核对 263 段源码。浏览器实际检查 32 章 175 个默认步骤、192 条导读在章内和导读页的对应关系，以及七个实验 20 种输入在 320、375、1120、1440 四种宽度下的输出。对照范围和待补内容见[验收边界](parity.md#go-实作主线的验证边界)。

## 2026-12-26 · 控制已启动的孩子

先看[Go 的差距清单](go-gaps.md)。`compare:surface` 对比固定 Git 对象的名称。`compare:book` 检查路径和符号。程序的实际行为通过[SDK 控制实验](original-dsh.md#四个子任务控制工具)另验。

| 章节 | 可复现的旧行为 | 本轮落点 |
| --- | --- | --- |
| [22](../book/22-roster.md) | 按目录长度限制启动，已经退出的孩子仍占用名额 | [Go](../go/cmd/dsh/sdk_spawn.go) 和 [TS](../ts/sdk-spawn.ts) 分开保存目录和活跃名额。上限 1，查价结束后可以再派库存 |
| [23](../book/23-wake.md) | 交付一律另排回合，正在等待的工具接不到消息 | [下一步收件箱](../go/cmd/dsh/sdk_directory.go)提交后唤醒，认领时再移除。测试两种投递顺序和三种结束原因 |
| [24](../book/24-followup.md) | 重启能恢复旧名字，但不能给它发送追问 | [Go 路由](../go/cmd/dsh/sdk_message.go)、[TS 路由](../ts/sdk.ts)复核创建关系和执行权。官方、Go 和 TS 的 3 × 3 写读组合分别检查子模型历史及新消息 |
| [25](../book/25-interrupt.md) | 只有整个进程退出才能打断子请求 | [Go 控制工具](../go/cmd/dsh/sdk_control.go)和 TS 检查调用者，只停本轮。中断后新旧用户输入可能被序列化为同一组块，模拟服务先匹配最新的追问 |

在干净副本按 22–25 顺序运行 `go run ./cmd/learn NN` 和 `-deep NN`，八组起点各自触发对应断言，换回参考实现后全部通过。修复过第 23 章进阶起点的引号转义，使第一次失败来自断言。`go test -v -count=1 ./cmd/dsh -run '^TestControlFlow$'` 实际启动 SDK，观察同一子 ID 的 `aborted` 和 `completed`。本地脚本模型不代表外部模型的工具选择。

将 `DSH_TEST_SUBAGENT_BIN` 指向固定发行包并设置 `DSH_TEST_AGENT_TIMERS=1`，`chapter 10 SDK (spawn|controls)` 共 67 项通过，包含三次真正到期。换用 `go build -race` 的 CLI 另跑不含三个长计时的 64 项。两组均包含官方发行包、本课程 Go 和 TS，计数还有跨程序组合及课程端独立边界。

此批内容的干净副本执行 `npm ci && npm run verify` 通过 534 项。该版阅读器的 25 章共 146 个默认步骤。用浏览器打开每一步的 Go 与固定版源码对照。新四章的十种条件在窗口宽 320、375、1120 和 1440 下分别验证。全书 152 行源码导读在正文和导读表共核对 304 次，224 段原版代码由固定提交逐段检查。以下为先前版本的阶段记录。

## 2026-12-26 · 用 Go 从第一条调用走到任务交付

| 读者做什么 | 这次实现在哪里 | 可以复查什么 |
| --- | --- | --- |
| 第 01–07 章逐步写出工具循环、权限、HTTP 和 SSE | [练习生成器](../go/cmd/learn/main.go)、[分章起点](../go/internal/exercise/chapters.go)、[报价客户端](../go/learn/cmd/quote/main.go) | 从 `go run ./cmd/learn 01` 开始，运行示例见[全书目录](../book/README.md)。同一个数量在脚本、回环 HTTP 和显式授权的模型路径上都有独立断言 |
| 第 08–16 章接入运行时 | [请求观察](../go/learn/08_trace.go)、[并发](../go/learn/12_batch.go)、[SDK](../go/learn/16_sdk_test.go) | 检查第二次请求，制造冲突、失败、审批拒绝和乱序。启动 Go 子进程定位回执与完成的分界 |
| 第 17 章验收一次代码修复 | [Go 验收器](../go/learn/17_repair.go)、[Go 工具](../go/harness/workbench.go)、[TS 工具](../ts/workbench.ts) | 内存文件先失败，经过读、改、读回后由宿主再次运行 Go 测试。只编译两份白名单文本 |
| 第 18 章从历史创建独立分支 | [Go 分支](../go/harness/fork.go)、[TS 分支](../ts/fork.ts)、[控制器](../go/cmd/dsh/sdk_controller_fork.go) | 八个切点、普通和压缩 V4、持锁快照、官方程序重新打开分支。原版 SDK 与课程控制器的区别见[协议](protocol.md#在活会话里选择控制器切点) |
| 第 19–20 章把任务交出去 | [Go 委派](../go/harness/delegate.go)、[TS 委派](../ts/delegate.ts)、[学员命令](../go/learn/cmd/team/main.go) | 验证命名、先收到回执再收结果、独立历史、取消待处理的 HTTP 和按到达次序交付。限单层只读子任务 |
| 第 21 章等待子任务交付 | [Go 客户端](../go/learn/21_tree.go)、[Go 服务端](../go/cmd/dsh/sdk_spawn.go)、[TS 实现](../ts/sdk-spawn.ts) | [对照官方进程和客户端](original-dsh.md#原版客户端怎样观察一棵任务树)，在首次空闲时保持子请求阻塞，复核最终交付 |
| 自己设计双商品报价 | [作业](../book/cart.md)、[验收](../go/learn/cart/quote_test.go)、[参考解](../go/learn/cart/quote.go) | `go run ./cmd/learn cart` 单独生成起点。要求工具范围受控、两次读能重叠、查价失败保留关联、宿主独立核价。只在 Go 教学层引入业务条件 |
| 重写运行时和检验自己的测试 | [运行时实作](../book/README.md#给-go-开发者的进阶实作)、[三组反向练习](../book/prove.md) | `-deep` 编译读者自己的函数。`-prove` 用同一份测试检查正确版本和三个独立错误版本。九处故障都已分别用起点与示范测试检查 |
| 同一处决定怎样在原版实现 | [源码导读](../book/reading.md)、[本机阅读器](../go/cmd/book/main.go)、[教学调研](teaching-research.md) | 21 个章节实验共 129 个默认步骤，每个都能打开 Go 位置及对应的原版片段。跳转按符号核对，正文、实验和代码均可只在本机阅读 |

### 这次怎样验收

- 在 Go 1.25.0 的空模块缓存中关闭下载，移除命令搜索路径中的 Node。旧的入门命令直接导入整个 `learn` 包，首跑需要后续章节的依赖。改用 `go run ./cmd/learn demo`，按入门页复现 3 件、4 件、只读目录和无效数量，得到 `total:21`、`total:28`、`tool_denied` 和 `invalid_arguments`。重复生成保留修改，`_work` 的第一题仍处于待修状态。`TestDemoNeedsOnlyGo` 在独立模块中保护这个边界。
- 前七章逐一运行起点和修复后的测试，`go list -deps` 核对练习包与两条示例命令均只用本项目和标准库，空缓存中新增模块文件为零。第 08 章起切到已有 Go 依赖的缓存，仍关闭下载且不安装 Node。重建完整学员代码后运行 `go test -count=1 ./_work`，跑通修复、团队交接和 `go test -race ./_cart`。首次使用需要先装好 Go 工具链，第 08 章及本机阅读器可能需要下载模块。
- 从空目录生成 `_work`，逐章验证 21 个起点能编译、会命中本章的失败断言，换回参考实现后成功。再次生成不会覆盖作答。分别跑过学员版本的 `shop`、`quote`、`repair` 和 `team`。在独立目录用 `-overlay` 逐个复现七组进阶练习的失败和修复。`go test ./internal/exercise` 验证反向练习中的起点和示范断言。
- 在单独的练习副本里，按正文代码块与文字补全第 01–07、15、16、19 章。按 `go test -v ./_work -run '^Test02'` 的方式逐步检查，复现 21 次符合预期的断言失败、1 次过早导入 `errors` 的编译错误和 10 章各自通过的结果。第 04 章依次检查空输入、回合预算、缺少回执、ID 关联，第 07 章另保留一次能接收文字但丢失工具的过渡版本。完成后分别运行 `go test -race -count=1 ./_work -run '^Test(0[1-7]|15|16)'` 和 `go test -race -count=10 ./_work -run '^Test19'`，两组均通过。其余章节补入参考实现后，`go test -count=1 ./_work` 也通过。
- 第 05 章另用 [`Test05Replay`](../book/05-policy.md#5同一个-call-2原版给模型看什么) 比较两个作用域。故意先执行再伪装成拒绝，两条结果和最终回答均正确，只有记录工具体进入顺序的断言失败。还原后学员目录跑过 `go test -race -count=3 ./_work -run '^Test05'`。原版 `UNKNOWN_TOOL` 与课程 `tool_denied` 的[证据分层](original-dsh.md#同一批调用只改变当前-agent-的权限)单列。
- 第 08 章另用 `Test08Delta` 复现“只传增量，下轮忘掉单价”。独立实战的空实现六组业务验收与单独的 HTTP 检查都失败，填回参考解后 `go test -race -count=10 ./_cart` 通过。另在独立副本中依次放宽数量、混入默认工具、改为串行、跳过金额比对、允许额外调用、取消范围检查、去掉错误标志和写死单价，八次都触发预期的测试。[网关测试](../book/cart.md#接上-http再换一次模型)另验固定的本机 HTTP 服务、缺少配置时拒绝联网与 Magpie 实测。
- SDK 第 10、28、38 阶段在 `tests/contract.mjs` 中保留 10 秒上限。单独选取认领修复、进程终止后恢复、压力裁剪及用量拆分，连续两轮各通过 94 项，包含子测试。
- 从 GitHub 的 14 个历史练习标签分别安装依赖。在主分支用 `npm run lesson -- <课号> --practice <练习目录>` 对照[目录里的起点和完成版](lessons/README.md#从哪一个失败开始)。001、015、034、045、065、071、081、089、093 九组全部先失败再通过。`lesson-09-start` 和 `lesson-09` 另做构建检查。
- `npm run check:course` 通过 44 项。`npm run compare:book -- <原版 Git 目录>` 对照固定提交中 46 个文件的 244 处引用，确认 200 段去重后的离线源码。`npm run compare:upstream -- <原版 Git 目录>` 跑过 12 个文件的 236 项检查，包含上游自测。[三方比较的具体对象](original-dsh.md#验证记录)另列。
- `compare:rpc` 的两端各三条响应与原版匹配。官方发行版完成初始化、请求、等待与关闭，官方 SDK 客户端分别驱动两个端口并完成 Go → TS → Go 交接。启用官方发行包的分支专项共 12 项通过，其中两项用官方进程写父档和重开子档。另启用官方子任务插件的专项共 20 项通过，包括六向交接、截断及课程独立的异常检查。
- 本机另以 Magpie 的 Kimi K3.1 Pro 核对报价、工具往返、独立修复验收和父子交付。回环测试与真实模型的区别、尚未实现的能力见[对齐账本](parity.md#go-实作主线的验证边界)。
- Chromium 自动化逐步打开 Go 与原版，检查高亮和源码一致性、切换、检索及进度。任务树和双商品报价各有一个正常样例、三个异常样例，逐步验证了其中的代码跳转。检查 48 个文档页面的 1,149 个章节跳转、216 份关联源码和 4 张图片，再逐个点击 384 个“读片段”入口。每次都核对固定提交、完整片段和高亮文字。第 05 章把定义缺失和定义替换分开。第 10、16、18 章另核对高亮不再落在解释性注释上。覆盖 320–1440 像素的布局与移动视口，未使用手机真机。

同一份原版代码可以被几章用来讲不同的问题。旧阅读器只按源码位置和符号找说明，第 05 章 `projectToolSchema` 的讲解被第 17 章的修复项目覆盖。新索引沿用[导读表](../book/reading.md)首列的章节路径。打开实验时以当前步骤引用的章节为准，即使切换了实验也能找到对应的那一行。`TestReadingGuideKeepsChapterContext` 检查五组复用符号。浏览器还直接用表格最后一列的正文核对了 128 份讲解在当前章节和导读表的 256 次预览，并逐一比对了 21 章默认实验的 129 个步骤。

**从 GitHub 下载到实际运行，分别验证了什么**

| 验证层 | 本次实际结果 | 结论的范围 |
| --- | --- | --- |
| 干净安装 | 从 GitHub 克隆当时的修复版，执行 `npm ci && npm run verify`。通过构建、格式、vet、Go 测试和 506 项契约与文档检查，跳过 0 项 | 默认使用固定输入和本地服务。原版包、固定源码、外部模型分别验收 |
| 初次读者 | 从 GitHub 克隆当时的入门版，未安装 Node 项目依赖时，按入门页顺序运行 `demo` 和 `01`。空模块缓存仍为零，第一题按预期暴露多余调用 | Go 1.25.0 已安装。读者使用的 `_demo`、`_work` 和其他作答目录均不入库 |
| GitHub 阅读 | 在文档更新后从 48 个 Markdown 文件提取 575 个带锚点的仓库内链接，按 GitHub 实际渲染的 30 个目标文档逐项核对，缺失 0 个 | 这里统计文稿中的链接。本机阅读器另有导航、自动生成的目录和代码对照入口 |
| 其他平台 | 当时的修复版在 macOS 上完成 Linux 和 Windows 的 amd64 交叉构建。两边均构建 `dsh`、`learn`、`book`、`repair`、`shop`、`quote`、`team`，另用 `go test -c` 编译学习包、报价实战、练习生成器和阅读器的测试 | 实际终端、进程和文件系统实验在 macOS 上运行。其余两个系统只验证编译 |

当时的修复版包含子任务模拟服务和阅读器的修复。随后只改动 10 份 Markdown 文件。另跑 `node --test tests/course.mjs`、`npm run compare:book -- <原版 Git 目录>`、`go test -count=1 ./cmd/book`，再复查网页、GitHub 链接和前述练习路径。默认全量检查的 506 项包含课程、进程和教材验收，不能作为原版功能覆盖率。

### 父会话空闲与任务树交付

第一次尝试跨进程交接时，两端能互相恢复，官方程序也能读取课程生成的父会话。反向读取原版父会话时两端都报 `session_corrupt`。逐步定位到还原系统片段时缺少 `tool:subagent`。按原版的 [`TOOL_SUBAGENT`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/index.ts#L213-L220) 识别顺序值 2800 后，恢复保留先前名称，同名重试没有触发新任务。把顺序改成 2801 的反例仍被拒绝。

[第 21 章](../book/21-tree.md)的 Go 进程实验还暴露了另一个独立问题。请求头和回合终点的 `reason` 字段类型不同，按联合结构提前解码会把合法帧判错。修复后按事件类型选取第二次解码的结构。`go test -race ./learn -run '^Test21'` 与 `go test -race ./cmd/dsh -run '^TestDeep21'` 均通过。

### 目录里出现了工具调用 ID

一次从 GitHub 干净克隆的验证中，`chapter 10 SDK spawn Go delivers B before A` 在 10 秒限时内没有完成。当天那次日志没有保留随机目录名，无法反查当次后缀。保持 Go 和 TS 的运行时不变，单独改变测试目录的前缀，找到了可稳定复现的错误。

| 工作目录的末段前缀 | 旧的模拟模型怎样判断 | 结果 |
| --- | --- | --- |
| `dsh-spawn-batch-2` | 首条请求不含 `batch-1`，发出委派 | 两端各收到 6 次请求，均通过 |
| `dsh-spawn-batch-1` | 在整个消息历史中搜到 `batch-1`，把工作目录当成回执，开始等待 B | 两端各收到 1 次请求，均超时。消息已组装，尚无子任务启动 |

[模拟模型](../tests/sdk-messages-fixture.mjs)改为检查当前输入的块类型和精确字段。保留会撞名的目录、10 秒上限和父会话交付断言。父会话提交两份 `tool_result` 后才让 B 完成，第一轮拿到 B 的交付后再让 A 完成。在临时目录名里同时放进父任务、两个子任务和回执的标记，Go 使用竞态检测构建，Go 和 TS 各 8 次均通过。再用原版进程和两端重跑 20 个子任务用例，官方客户端另测两端订阅。

[第 21 章](../book/21-tree.md)的 `Test21SDKTree` 也在目录名里放入 `call-price`。分别在独立的 Go 练习目录和参考测试重现一次请求就提前结束的错误。按本章的块类型判断后恢复 4 次请求，首次空闲仍有 1 个孩子待交付，最终归零。

### 持久终端的启动退出

一次完整回归里，TypeScript 的第 47 阶段出现启动即退出用例失败。当时只留了测试摘要，无法反推出那一次的唯一原因。隔离实验在每次查询进程表时增加 510 毫秒开销，复现了子进程已经退出且没有后代时仍反复扫描，最终命中两秒启动限时的情形。

[Go](../go/cmd/dsh/sdk_bash_unix.go) 和 [TS](../ts/sdk-bash-processes.ts) 等已有的进程观察结束，如果根进程已收割且没有已知后代，就停止多余清理。已追踪的后代仍要清理。新增[回归断言](../tests/contract.mjs)检查空树的扫描次数。加压实验修复前 3 次超时，修复后 3 次都得到启动退出分类，保留原限时。更早的第 10、28、38 阶段超时复盘见本文末尾。

另一次干净副本验证在 Go 首次启动退出一项失败，原摘要同样没有留下断言差值。单独按原用例复跑 24 次都通过，因此又把启动前的耗时拆出来。macOS 上 12 轮交替测量，同样的 `exit 7`，首次直接执行刚写好的脚本耗时 365–415 毫秒，重复执行 8–11 毫秒。用已有的 `/bin/sh` 读取新脚本耗时 8–12 毫秒。这里记录的是本机观察，不能据此断定系统为何产生这段差值。

保留终端 1000 毫秒、工具 2000 毫秒的时限，在两份独立夹具中都让脚本先等待 750 毫秒再退出。直接执行组的 Go 和 TS 各 3 次都在首次请求收到 `STARTUP_TIMEOUT`，预期是 `STARTUP_EXITED`。改成解释器读取脚本，两端各 3 次都按预期退出，且后续命令成功。加压只用于验证机制，没有写进正式夹具。这证明固定开销足以改变错误分类，无法追溯原失败时刻的实际耗时。

[正式夹具](../tests/persistent-bash-fixture.mjs)使用同一个系统解释器和同一段脚本，保留首次运行标记、下一次重开、时间上限和错误断言。新增测试检查源文件不必可执行、路径中的空格得到保留、退出码为 7。双端第 47–49 阶段 38 项全部通过，固定官方发行版 18 个场景也通过。[动手复查](labs/sdk-parity.md#42-bash-何时接收第一条命令)

## 历史检查点与阶段记录

课程以终端中的一个请求为起点。100 小课沿 provider、消息状态机、工具管线、持久化和进程边界逐步实现。官方 TS 源码提供对照，课程 TS 和 Go 分别实现同一 wire contract。按阶段 tag 可以从上一版代码继续做。

| 阶段和 Git 检查点 | 实现入口 | 验收行为 |
| --- | --- | --- |
| `lesson-00` | `AGENTS.md`、`tests/contract.mjs` | 工程约定、骨架和可复现的首个失败 |
| `lesson-01`、`lesson-02` | `go/harness/runtime.go`、`ts/runtime.ts` | 单回合、工具回填、多工具顺序、错误与终止 |
| `lesson-03` | `go/harness/tools.go`、`ts/tools.ts` | profile 约束 schema 曝光与真实 dispatch |
| `lesson-04` | `go/harness/store.go`、`ts/store.ts` | 进程重启、双语言互读、失败回合隔离 |
| `lesson-05` | `go/harness/deepseek.go`、`ts/deepseek.ts` | 回环 HTTP/SSE、分片合并、断流、并发提交冲突 |
| `lesson-06` | `go/cmd/dsh/rpc.go`、`ts/rpc.ts` | 持续输入、通知、错误隔离、终止和重放 |
| `lesson-07` | `go/harness/extensions.go`、`ts/extensions.ts` | 示例插件装配、重复注册和权限回归 |

课程 `run` 和 RPC 的存储以完成的回合为提交边界，同一 revision 冲突时拒绝后提交者。工具按确定顺序执行。SDK 衍生阶段进一步记录中断事件，并让允许并行的工具体重叠执行。 [源码索引](sources.md)

## 验收记录

- `npm ci && npm run lesson -- 100` 通过。第 100 课调用 `npm run verify`，完成两端构建、Go 格式和 vet 检查，以及 14 项 Go/TS 共享契约与 2 项课程/链接验证。
- 用独立 Git 快照验证阶段 02 的红灯和绿灯，以及 `lesson-04-start`、`lesson-07-start` 各自的教学红灯。
- README 示例运行真实本地进程，验证双语言工具输出、能力配置、跨进程回放与 stdio RPC。
- 对照固定上游 commit 逐条核对源码链接及行号。模型请求和 SSE 使用本地回环服务验收。实际账号调用未执行。

## 第二版重做

上一版的 100 课可在 `lesson-07` 回看。这版继续使用十个单元与历史阶段快照，逐单元重写实现教程。每个单元保留独立的代码定位，并把用户输入、模型消息、判定和失败放进同一条时间线。

新增实验把原先只存在于最终答案里的事件移到可观察的执行路径。运行时调用观察者，应用在副作用之前写入仅含执行元数据的尝试日志。JSON-RPC 可以在响应前推送显式订阅的事件。会话历史仍以回合记录为提交点，记录通过尝试 ID 与观察日志关联。系统在重启后区分已提交、有显式失败和仍缺终态的尝试。该路径沿用同一工具回环和同一 provider 边界。

| 顺序 | 改动 | 验收 |
| --- | --- | --- |
| 1 | 先增加共享的第 08 阶段契约和失败起点 | 旧进程无法查询尝试或在模型阻塞时推送事件 |
| 2 | 在 Go、TS 的运行时接入观察者，在 App 提交路径写关联 ID | 成功、失败、断进程分别有独立证据 |
| 3 | 两种 CLI 查询尝试，两个 RPC 在订阅时即时推送 | 跨语言读同一 store，等待模型期间可以观察已落盘的序号 |
| 4 | 重写十个单元，加入贯穿实验和独立的教材检查 | 逐单元核对实现路径，重跑完整门禁及练习起点 |

### 第二版证据

- `lesson-08-start` 的独立快照在尝试查询处预期失败。第 08 阶段通过 8 个契约，覆盖活跃进度、跨语言读取、显式失败、提交冲突、中断前缀、损坏行、缺失证据及写盘失败。
- `npm ci && npm run verify` 通过 25 项。第 089 课可以单独选择挂起与中断实验。
- 十个单元都通过入口连到 [逐步对照](original-dsh.md)。固定上游自身的 145 个离线测试与一项三端 HTTP 用例通过。相同字节的 SDK transport 比较通过。
- 上游官方 `0.2.3-alpha.3` 的 sdk-minimal CLI 实测通过。观察到提示收据、会话事件、等待、关机，以及回环 Messages 请求与 JSONL 落盘。真实账户与外部模型未调用。

## 第 09 阶段

从 `lesson-09-start` 构建原版 SDK 的 stdio 接入和 Messages 适配。Go 使用每会话的单消费者和连接级编码锁。TS 用 Promise 驱动每会话队列，独立等待任务避免阻塞 stdin。两种 profile 都复用原有运行时和提交存储。第 09 阶段只持久化已完成的会话历史。原版客户端和受控 HTTP 的证据见 [第 09 阶段实验](labs/sdk-parity.md)，全量目标与后续差距以 [对齐账本](parity.md) 为准。

## 第 10 阶段

从 `lesson-09` 的 `unknown_session` 开始验证崩溃恢复。原版探针启动真实发行版，在排队事件到达磁盘后强杀。Go 和 TS 分别投影时间线，恢复未开始的认领与已开始的用户历史，成功 revision 关联 SDK 消息 ID。`npm run lesson -- 10` 跑四种进程组合的强杀恢复和两组精确截断用例。 [进程恢复实验](labs/sdk-parity.md#5-强杀以后恢复排队输入)

## 第 11 阶段

助手声明、工具开始和结果独立落盘。原版探针截取真实只读工具批次的日志，课程端在四种进程组合上复现已结算、已开始和未开始三种状态。恢复按声明顺序补齐台账，在下一次模型请求中保留完整工具会话历史。运行 `npm run lesson -- 11`。 [工具中断实验](labs/sdk-parity.md#6-工具启动以后断进程)

## 第 12 阶段

以原版 `executeToolBatch` 为基线，Go 与 TS 各自加入 SDK 工具并发协调循环。已开始调用的数量控制滚动补位，模型位置控制结果结算。用阻塞工具验证独占屏障和取消后排空，核对 `ABORTED`、`ABORTED_BEFORE_DISPATCH`、引用的事件序号以及下一次模型请求。运行 `npm run lesson -- 12`。 [有序并发实验](labs/sdk-parity.md#7-并发派发和有序结算)

## 第 13 阶段

Magpie 上的 Kimi K3.1 Pro 实际流先返回了推理块。Go 与 TS 对照原版 DeepSeek Messages 翻译和回放逻辑，保留顺序、推理和当前模型的签名。`npm run lesson -- 13` 验收两端互读，以及换模型以后去掉签名。 [推理流实验](labs/sdk-parity.md#8-从真实模型定位推理流差异)

## 第 14 阶段

以发行包的工作目录实验为基线。通过 SDK 的 get 和 set 复现延迟创建、相对路径、符号链接、目录消失后恢复，以及变更通知在下一次模型请求中的顺序。创建目录由独立头记录保存，生效目录从 SDK 日志投影，目录切换与通知入队同一次写入。步骤记录对应的用户输入与上下文。第 14 阶段复跑两个跨语言强杀恢复用例与两个活跃回合用例。 [会话工作目录实验](labs/sdk-parity.md#9-工作目录从宿主进入下一步)

## 第 15 阶段

先用固定发行包确认默认 profile 的斜杠文本回落，然后在挂载原版 commands 与 command-compact 的同一 profile 验证原生命令。两端保持默认回落，增加显式的压缩命令装配。命令记录、摘要请求和对模型历史的替换分开验收。压缩成功后的上下文由事件投影恢复，保留已有成功回合的记录。共享用例同时验证命令回执、完成通知、并发冲突与跨语言强杀恢复。 [查询与压缩实验](labs/sdk-parity.md#10-斜杠查询和手动压缩)

## 第 16 阶段

从官方发行包的视觉内联请求和纯文本降级分别取得证据。先补跨进程测试，再让 SDK 在收据前校验整批图片并发布内容寻址对象。会话、回放和压缩投影保持原始文本与图片的顺序。模型入口根据路由选择读回并校验图片，或生成原版的文字占位符。最后分别验证 Go 和 TypeScript 把同一份课程存储交给另一端续跑。

`npm ci && npm run verify` 通过 67 项，原版四组附件测试通过 66 项、跳过 1 项。固定版 SDK 客户端在两端离线上传成功，在本机 Magpie 的 `kimi/k3.1-pro` 上识别同一张合成蓝图。 [图片准入与回放实验](labs/sdk-parity.md#11-sdk-图片上传与回放)

## 第 17 阶段

1. 固定发行包调用回环 Files API，用 multipart 提交图片与有效期，随后在 Messages 引用 provider file ID。让回环明确拒绝该 ID，验证只补传失效文件并重新发一次 Messages。
2. 课程先走共享用例的失败起点，再在两端实现独立的文件解析、凭据作用域索引和错误回退。索引记录按标准化图片哈希区分，两个进程以同一把记录锁协调上传与失效。
3. 双向交接后从同一索引复用，模拟切换凭据、拒绝旧 ID、补传也失败等条件。用固定版 SDK 和 Magpie 复查实际图片回合，在对齐账本注明仍与原版不同的存储与清理行为。

`npm run lesson -- 17` 通过 8 项，`npm ci && npm run verify` 通过 75 项，固定原版 Files 测试通过 154 项。Magpie 对两端的 Files 路径均返回 404，随后两端内联的 Messages 请求均成功识别蓝色。 [上传与失效实验](labs/sdk-parity.md#12-files-api-上传复用与失效)

## 第 18 阶段

1. 将固定原版的每请求图片上限设为 2，用同一内容的三次出现记录 `image/offload`、真实 Messages 和重启后的投影。
2. 让 provider 按 Files 原始字节和内联编码字节分别计算需要去掉的出现次数。SDK 普通步骤和原生摘要收到结构化失败后，按当前请求次序将选择持久化，再重试同一个步骤或摘要。
3. 验证两种语言都能接手被杀进程的卸载事件。切到纯文本路由时，所有图块在原位置显示纯文本占位。切回视觉路由后，原卸载占位恢复，同一附件的新出现位置仍可发送。第 29 阶段补了这条路由切换的原版探针。

`npm run lesson -- 18` 通过 6 项，`npm ci && npm run verify` 通过 81 项，固定原版卸载与压缩测试通过 71 项。Magpie 的 `kimi/k3.1-pro` 在两端均按顺序返回 `GREEN BLUE`，两端事件都只选中第一处。 [卸载与投影实验](labs/sdk-parity.md#13-图片超限后的持久卸载)

## 第 19 阶段

1. 用固定版 SDK profile 从选定目录读取无扩展名 PNG 和不存在的图片，记录工具定义、结果块、`meta.path`、错误代码和 Messages 里的嵌套顺序。
2. 将图片结果挂到 SDK 工具注册、并发结算、事件恢复和 provider 内联及 Files 解析路径。图像内容在结果发出前放入同一个规范化对象库。
3. 在原始图片消失后换语言接管已有工具结果，分别验证纯文本模型的执行前拒绝、预算超限后的工具图片投影以及实际 Magpie 工具往返。

`npm run lesson -- 19` 通过 6 项，`npm ci && npm run verify` 通过 87 项，固定原版读图及 Files 测试通过 90 项。固定 SDK 客户端在两端调用 Magpie 的 `kimi/k3.1-pro`，由模型发起 `read_image` 后均返回 `BLUE`。 [本地图片与结果回放实验](labs/sdk-parity.md#14-让-read_image-的结果回到模型)

## 第 20 阶段

1. 固定发行包核对 `initial`、`series`、`resume` 的请求头时间点，比较显式调用参数、适配器默认参数和真实 HTTP 请求。补上双向恢复及图片卸载、摘要替换的共享失败用例。
2. SDK 将有效生成参数和工具 schema 纳入请求头，单独登记实际路由上下文。普通模型调用从相同的已解析参数构建 HTTP 请求，卸载重试重新判断序列。
3. 用两种语言交换已有日志，检查同路由的推理档位继承、输出上限重算和变更路由后的上下文。摘要请求仍由原来的压缩标记登记。

`npm run lesson -- 20` 通过 4 项，`npm ci && npm run verify` 通过 91 项。固定发行包的头快照和卸载探针通过，固定上游四组测试通过 61 项。两端经 Magpie 发出的 `low`、512 token 请求与 SDK 日志一致，模型均回答 `READY`。 [生成参数与请求序列实验](labs/sdk-parity.md#15-请求头生成参数与请求序列)

## 第 21 阶段

1. 从固定发行包对照部署提示的首次提交、重启替换、Flash 与 Pro 投影，以及压缩后系统首节点的重建。
2. 两端在步骤内记录 `system/message`，把有效提示从会话表层投影到 provider 请求。压缩区域保留系统首节点，摘要后重建部署提示。
3. 同一份会话轮流交给两端，检查清空提示、切换路由和重建后的 HTTP。用实际模型验证部署提示进入真实请求。

`npm run lesson -- 21` 通过 4 项，包括摘要成功后由另一种语言恢复并重建。`npm run verify` 通过 95 项，Go 通过竞态检测。固定发行包探针通过，固定原版的提示准入、agent loop、Messages 序列化和手动压缩四组测试通过 230 项。两个课程进程通过固定 SDK 客户端请求 Magpie 的 `kimi/k3.1-pro`，日志与 HTTP 的系统提示一致，响应均为 `ORCHID`。 [系统提示实验](labs/sdk-parity.md#16-系统提示路由投影与压缩重建)

## 第 22 阶段

固定版发行包已验证工具目录在重启后的增减。新增工具记录在 `developer/message` 中并引用新请求头。Flash 发送延迟加载声明及历史激活块，Pro 直接声明可用工具。从 Flash 移除工具会重建声明并省略旧激活块。 [固定版工具目录实验](labs/sdk-parity.md#17-工具目录变更与路由投影)

1. 用现有 `status-only` 和默认工具目录制造跨进程增减。先比较新增及删除事件、请求头引用、激活块位置和实际声明。
2. 两端把工具变更与请求头同批持久化，恢复时独立折叠工具目录和消息表层。仅模型请求使用延迟加载投影，执行从当前工具目录取权限。
3. 复跑 Go ↔ TypeScript 的接管、跨模型的投影、移除后的声明重建及旧日志恢复，再用固定 SDK 客户端验证 Magpie 上的工具往返。

`npm run lesson -- 22` 通过 6 项，`npm ci && npm run verify` 通过 101 项，Go 通过竞态检测。固定发行包探针通过，固定原版的工具历史、内容投影、agent loop、Messages 序列化和压缩测试通过 312 项。Magpie 的 `kimi/k3.1-pro` 在两个课程进程中调用新增的 `catalog_total`，根据 `total:28` 给出 `28`。 [工具目录实验](labs/sdk-parity.md#17-工具目录变更与路由投影)

## 第 23 阶段

固定发行包的 `usage` 探针核对了多帧更新、缓存用量、格式错误、工具块裁剪和摘要上限。两端按相同边界保存已交付内容、用量和结束原因。 [固定版用量和结束原因实验](labs/sdk-parity.md#18-模型用量和输出上限)

1. 用同一份 SSE 夹具比对正常结束、达到输出上限、用量字段覆盖和工具块裁剪。
2. 两端让普通回合保存已输出内容和用量，跨语言重启后继续回放。压缩只有完整摘要才提交，成功时保存自身用量。
3. 区分故障夹具、固定版 SDK 和 Magpie 真实请求，复跑阶段门禁及全量门禁。

`npm run lesson -- 23` 通过 6 项，`npm run verify` 通过 107 项，Go 通过竞态检测。固定发行包探针通过，固定源码的 SSE、组装器、回合循环和压缩共 308 项通过。固定 SDK 客户端经 Magpie 发送的四次请求均返回 200。两个 32 token 限额请求均返回 `max-tokens`，四次请求的 SDK 用量都与网关 SSE 逐项一致。 [模型用量实验](labs/sdk-parity.md#18-模型用量和输出上限)

## 第 24 阶段

固定版 `usage` 探针确认了成功流分片、拒答用量、断流尝试及主动关机。两端把这些结果写入同一套 SDK 事件，由表层重放决定续轮能收到的内容。 [助手流与失败尝试实验](labs/sdk-parity.md#19-助手流片段和失败尝试)

1. 用回环 SSE 保留文本、推理及工具参数的原始边界和时间差。模型达到上限时，原始流留下工具片段，正式回放只含有效内容。
2. 拒答和提前断流写入 `assistant/attempt`，普通错误不改变对话表层。验证换语言恢复后模型仍只收到有效历史。
3. 用固定发行包和两端黑盒验证分片与结算，并从 Magpie SSE 检查真实分片与会话记录。
4. 主动关机时持久化已交付的正文和推理，保留未派发工具的原始流片段。换另一种语言恢复会话并截获续轮请求，核对模型收到的前缀。

`npm run lesson -- 24` 通过 4 项，最终 `npm run verify` 通过 111 项，Go 通过竞态检测。固定发行包探针和固定源码的五组相关测试均通过，共 227 项。Magpie 的 `kimi/k3.1-pro` 在两端分别完成一次工具调用和续轮，四次 HTTP 均返回 200，原始 SSE 与会话里的三类分片逐条一致。本阶段同时补齐 Flash 历史工具激活的 beta 请求头，双向验证它与 Files 标记的组合。 [助手流实验](labs/sdk-parity.md#19-助手流片段和失败尝试)

## 第 25 阶段

固定版 `provider-errors` 探针验证了 HTTP 429 短等待后在同一步重试、HTTP 401 直接结束，以及 provider 要求的等待超过策略上限时直接结束。两端接入了请求级错误分类、同一步重试和事件结算。 [请求错误与重试实验](labs/sdk-parity.md#20-请求错误与同一步重试)

1. 规范化 HTTP、带内和连接错误，保留状态、分类及 `Retry-After`，用本地固定文案结算。
2. 按 SDK 模型步骤写失败尝试、退避决定和实际启动。重用已接纳的输入，限制次数与延时并支持关机取消。
3. 验证跨语言恢复、原版探针、受控错误之后的真实 Magpie 请求及全量门禁。

`npm run lesson -- 25` 通过 4 项，最终 `npm run verify` 通过 115 项，Go 通过竞态检测。固定发行包探针通过，固定源码的 SSE、错误规范化、重试策略和传输恢复等六组测试通过 119 项。回环入口注入 429 后，两端等待 35 毫秒再经 Magpie 请求 `kimi/k3.1-pro`，两次真实调用均返回 200。 [请求错误与重试实验](labs/sdk-parity.md#20-请求错误与同一步重试)

## 第 26 阶段

固定版 `auto-compaction` 探针确认，上下文超限先结算失败尝试，再对正在执行的回合生成摘要。检查点提交后，同一步开启新请求序列并从替换后的历史续跑。

1. 复用摘要、检查点替换及落盘事务，为自动压缩记录活动回合和摘要请求标记。每个步骤只尝试一次自动压缩，普通退避另行计数。
2. 由提交后的表层重建当前模型请求，更新系统提示和被替换的目录快照。成功回合仍按原输入写 journal，用于跨进程关联。
3. 回环覆盖成功、摘要失败、重发超限及摘要过程中强杀。固定版探针通过，固定源码四组压缩测试共通过 176 项。Go 与 TypeScript 各将压缩后的请求交给 Magpie 的 `kimi/k3.1-pro`，两次均返回 HTTP 200。超限与摘要由回环注入。

`npm run lesson -- 26` 通过 4 项，`npm run verify` 通过 119 项，Go 通过竞态检测。

第 27 阶段接入提前压缩和路由切换触发。 [第 26 阶段实验](labs/sdk-parity.md#21-上下文超限与自动压缩)

## 第 27 阶段

固定发行包的 `pressure-compaction` 探针通过。第二轮留下超过测试阈值的历史，第三轮在 `step/start` 前完成摘要，第一次普通请求已带检查点和上一轮的尾部回复。固定源码的令牌测量、请求投影、路由计价及压缩共四组，通过 180 项。

1. 两端从持久请求头和表层计算压力，并可用相同请求头上次真实用量作为保守基线。超过阈值时先提交历史替换，再接纳当前步骤输入。
2. 在两步工具回合中验证旧长文被替换。工具调用和结果留在同一侧，原输入及工具结果仍可从 journal 读取。
3. 换模型时用目标窗口判断压力，经上一条成功路由摘要。摘要失败则拒绝切换并退回待处理输入。换回旧路由可读回并继续执行。
4. 固定 SDK 客户端经 Magpie 请求 `kimi/k3.1-pro`，两端的真实摘要与续轮四次 HTTP 均返回 200。用于触发压力的前两轮使用合成回复。

`npm run lesson -- 27` 通过 6 项，`npm ci && npm run verify` 通过 125 项，Go 通过竞态检测。

第 28 阶段接入工具结果裁剪，第 29 阶段接入路由专属图像计价。逐模型策略配置仍待对齐。 [第 27 阶段实验](labs/sdk-parity.md#22-按令牌压力提前压缩)

## 第 28 阶段

固定发行包的 `tool-prune` 探针通过。显式挂载裁剪器后，压力先触发工具结果替换，原版重新计量后直接以短结果进入第二步。固定源码的裁剪、挂载和压缩后端测试通过 143 项。

1. 两端逐项保存原工具结果、裁剪估价及替换型工具结果。按 Unicode 码点切割文本，保留图片块、卸载位置和原调用的元数据。
2. 提前压缩先裁剪再重新计量，低于阈值时跳过摘要。超限路径检查持久进展，摘要失败后仍可用已裁剪结果重发同一步。
3. 双向复跑完整和裁剪路径。强杀后恢复已提交的替换，首次请求标记新序列。篡改替换引用的日志拒绝恢复。
4. 两端执行真实本地 `read_image` 后，将短文本及内联图送入 Magpie 的 `kimi/k3.1-pro`，两个续轮均返回 HTTP 200 和 `READY`。首轮工具调用与压力用量由回环注入。

`npm run lesson -- 28` 通过 4 项，`npm ci && npm run verify` 通过 129 项，Go 通过竞态检测。

[第 28 阶段实验](labs/sdk-parity.md#23-裁剪工具结果)

## 第 29 阶段

固定发行包通过发送尺寸、三条图像压力和卸载后换路由的探针。固定源码的图像变体、视觉计价及计量折叠等四组共 74 项通过。

1. 两端分别实现原版的视觉网格、尺寸投影及编码预算。读取源对象后在请求中使用投影 JPEG 或 WebP。Go 使用 Go 1.22 起可构建的无 CGo WebP 编码器。 [Go WebP 编码依赖](https://github.com/gen2brain/webp/tree/v0.5.0)
2. Files 按实际发送字节复用上传。跨语言重新构造内联请求时验证尺寸、格式和原附件引用。按视觉、纯文本和卸载分别估价，摘要使用相应估价检查缩减幅度。
3. 两端经 Magpie 请求 `kimi/k3.1-pro`，回环入口校验内联 JPEG 和 WebP 的实际尺寸及透明通道。两个真实请求均返回 HTTP 200 和 `READY`。

本阶段的 `npm run lesson -- 29` 通过 5 项。图片卸载、工具图片及本阶段联合回归通过 17 项。`npm ci && npm run verify` 通过全部 134 项课程和契约检查。Go 竞态检测和无 CGo 测试也通过。

编码字节可因后端而不同。第 30 阶段加入持久请求变体缓存，第 31 阶段对齐图片预算错误的失败事件。逐模型策略继续核对。 [第 29 阶段实验](labs/sdk-parity.md#24-请求图像尺寸与令牌压力)

## 第 30 阶段

固定发行包用两张合成图证明了请求变体的磁盘键、重启读取、无效文件替换和健康文件复用。

1. 先跑无缓存的两端。跨语言续轮找不到变体文件，并发的两端各上传一次同一张图。保留固定发行包生成的两个策略哈希作为双端验收的预期值。
2. 两端在校验原对象后按策略哈希读取请求变体。未命中时锁定该键、复查变体、编码并用临时文件发布。会话继续引用原对象，Files 继续按实际发送字节查找上传记录。
3. 双向换语言验证重启后复用变体和 Files ID。写入损坏字节或尺寸有效的 CMYK JPEG，检查修复只替换一个缓存文件。再破坏源对象，确认有暖缓存也会报错。 [第 30 阶段实验](labs/sdk-parity.md#25-跨重启复用请求图像变体)

第 30 阶段通过 3 项，固定发行包的两个策略键都与课程匹配。`npm ci && npm run verify` 通过全部 137 项。Go 的竞态检查和无 CGo 测试通过。经 Magpie 的两个真实首轮和两个换语言续轮均返回 HTTP 200，续轮实际发送字节与磁盘缓存一致。

## 第 31 阶段

固定发行包验证同一个普通步骤先后超过 Files 与内联预算，两个失败的 `offloadImages` 分别为 2 和 1，实际只发出一次 Messages。手动摘要的内联超限在原压缩序列内恢复。

1. 让两端的 Messages 适配器生成带失败结束块的流，SDK 统一在活动步骤内记录尝试、持久化卸载，再按日志的投影续跑。摘要继续在自己的生命周期内处理卸载。
2. 强杀已经发出首个合法 HTTP 请求的 Go 或 TS 进程，从另一端恢复并继续。两条尝试和对应的卸载位置都可读回，续轮只向模型提交保留的两处图片及三条占位。 [第 31 阶段实验](labs/sdk-parity.md#26-记录图片预算失败尝试)

`npm run lesson -- 31` 通过 2 项，图片卸载、工具图片、请求头和本阶段联合验证通过 18 项。裁剪回归核对两次失败依次为 `IMAGE_OFFLOAD_REQUIRED` 和 `CONTEXT_WINDOW_EXCEEDED`。最终 `npm ci && npm run verify` 通过全部 139 项，Go 竞态和无 CGo 测试通过。使用固定 SDK 客户端经 Magpie 的 `kimi/k3.1-pro` 验证两端，各自的唯一一次实际 Messages 返回 HTTP 200 和 `READY`。

逐模型图像策略的固定版探针已建立。原图 `1224×1429` 在默认、低像素和另一数值预算下分别发送 `1187×1386`、`474×553` 和 `878×1025`。等效面积策略共享缓存和 Files ID。编码字节相同的两种不同策略有各自的变体和 Files ID。 [逐模型策略的原版基线](labs/sdk-parity.md#27-原版的逐模型图像策略)

## 第 32 阶段

1. 同一个原版模型目录片段接入两端的 `--patch`。发送投影、文件缓存与图像估价读取同一模型策略。默认网格、等效像素目标和编码软目标各自按固定版证据生成变体键。
2. 在同一会话交替启动 Go 与 TypeScript。逐项检查六个路由的图像实际尺寸、五个原版变体哈希和 Files ID。使其中一个旧 Files ID 失效，只替换对应变体的租约。
3. 固定版和两端共同验证默认投影触发摘要及 `low` 投影跳过摘要。通过实际 Magpie 请求验证 Go 首轮的 `474×553` 和 TypeScript 跨语言续轮的 `878×1025`，两次均返回 HTTP 200 和 `READY`。 [第 32 阶段实验](labs/sdk-parity.md#27-原版的逐模型图像策略)

`npm run lesson -- 32` 通过 6 项，Files、图像计价和变体缓存联合验证通过 22 项。`npm ci && npm run verify` 通过全部 145 项。Go 竞态检查和无 CGo 测试通过。

原版 Files 配额探针已录下两页查询、一次回收、上传重试及重启复用。验证使用回环合成库存。 [原版配额基线](labs/sdk-parity.md#28-原版的-files-配额恢复)

## 第 33 阶段

1. 两端使用 `--patch` 里的 `fileQuotaCleanupBatch` 启用回收。上传错误先判断是否配额不足，再进入回收或原有的限流重试。同一次上传在回收一次之后仍然失败，就回到内联路径。
2. 固定发行包及两端分别进两页库存，先完成分页，再依创建时间回收最旧候选。两个重叠上传共享同一批回收，各用一个名额。
3. 双向重启复用回收后发布的 Files ID。回环验证显式设置缺省、仅有普通文件、后页元数据无效及持续配额四类回退。 [第 33 阶段实验](labs/sdk-parity.md#28-原版的-files-配额恢复)

`npm run lesson -- 33` 通过 6 项，固定发行包的单次与重叠配额探针均通过。Go 竞态检查、带竞态检测的两项重叠回收契约和无 CGo 测试通过。回环夹具模拟持续配额不足，Go 和 TypeScript 的内联 PNG 均经 Magpie 的 `kimi/k3.1-pro` 返回 HTTP 200 和 `READY`。TypeScript 首次进入 SDK 重试，单请求探针结束后单独复跑成功。

全量首跑发现 TypeScript 调度夹具仍使用旧的 `serveSDK` 调用方式。补齐会话目录和适配器配置后，第 12 阶段 7 项通过，`npm run verify` 重跑 151 项全部通过。固定版 SDK 客户端在两端的离线交接探针通过。

固定发行包的 `images-files` 探针已核对 `files-v3.json` 的时间单位、作用域隔离、文件失效后的代际替换和退出进程的写锁接管。原版与课程的租约磁盘互读待实现。 [原版磁盘索引基线](labs/sdk-parity.md#29-原版的-files-租约磁盘索引)

## 第 34 阶段

1. 两端采用原版 `files-v3.json`、毫秒时间、认证作用域以及 PID 写锁。有效租约无锁读取。遇到陈旧 ID，仅在作用域、变体和旧文件 ID 同时匹配时移除映射。旧课程租约在首次命中时迁移。
2. 固定发行包在五个独立进程中依次接力原版、Go、原版、TypeScript、原版。九个 Messages 请求共上传三次。两端分别替换一代旧 Files ID，原版两次读到新代。两端并发测试覆盖等待仍在运行的写者、接管已退出进程的锁，以及竞争后的重复上传清理。 [第 34 阶段实验](labs/sdk-parity.md#29-原版的-files-租约磁盘索引)
3. 固定 SDK 客户端经回环将同一租约的图片字节发给 Magpie 的 `kimi/k3.1-pro`。两端均收到 HTTP 200 和 `READY`，总计一次本地 Files 上传。最终探针在回环中将模拟引用转为内联图片，并去除工具声明来单测模型回合。

`npm run lesson -- 34` 通过 7 项，`npm ci && npm run verify` 通过全部 158 项。Go 竞态检查和无 CGo 测试通过，Windows amd64 无 CGo 构建通过。

整轮用量的原版基线使用固定发行包的 `deriveTurnTokenUsage`。一条合成回合包含用量 15 的失败尝试与用量 19 的重试，原版汇总为 34。去掉失败尝试的用量或最后的 `turn/end` 后，原版不提供总量。整轮规则由浏览器的回合尾部消费，待在课程两端的已持久事件上验证并实现。 [原版用量折叠](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/turn-usage.ts#L178) · [原版回合尾部](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/client/ui-chat/src/client/conversation-nodes/turn-tail.ts#L91)

## 第 35 阶段

1. 固定发行包 `usage-turns` 覆盖 15 个整轮边界样本。原生 SDK 和两端还执行同一组回环场景，四轮经六次请求得到 `28`、省略、`12`、`16`。失败尝试证据齐备时纳入总量，证据缺失时省略该回合的总量。
2. `usage <session>` 从课程 SDK 时间线只读投影。任一端都能读取另一端的会话，写者挂起与关闭后均有验收。读者忽略残行，报告完整损坏行，查询未知会话不创建文件。 [第 35 阶段实验](labs/sdk-parity.md#30-从持久事件核算整轮用量)
3. 固定 SDK 客户端经 Magpie 请求 `kimi/k3.1-pro`。两端各完成一轮正常调用和一轮注入 HTTP 429 的重试，四次真实 Messages 均返回 HTTP 200 和 `READY`。正常回合用量在对应进程中为 Go 217、TypeScript 208，两种读者均逐字段匹配各自的原始 SSE。重试回合的首次拒绝由回环生成，缺少用量，两个读者均省略整轮总量。

`npm run lesson -- 35` 通过 4 项，`npm ci && npm run verify` 通过全部 162 项。Go 竞态检查和无 CGo 测试通过。另用同一随机种子生成 320 条合成回合，两种 CLI 与固定发行包的用量投影逐条一致，其中 178 条给出总量。

固定发行包已验证不同于单回合的会话级 `tokenUsage` 投影。相同尝试更新时替换旧样本，`llm/retry-started` 之后再累加下一次尝试。摘要事件不入该统计，开放回合已有用量时即可更新。四桶样本得到非缓存输入 20、输出 5、缓存读取 6、缓存写入 2。 [原版会话用量投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L111)

## 第 36 阶段

1. 固定发行包 `usage-session` 验证版本 2 的投影和 18 个事件检查点。原生 SDK 的六次回环请求覆盖开放回合、工具续步、429 重试、拒答和最后一次正常回复。最终四个计数为 `47 / 21 / 4 / 0`。
2. 两端新增 `usage --session <session>`，复用只读事件快照，验证未知会话的零值、开放回合的已结算用量、残行、非法计数和跨语言重启。额外对照了 24 份合成会话，480 次 TypeScript 状态更新及 24 份 Go 快照均与原版一致。 [第 36 阶段实验](labs/sdk-parity.md#31-会话累计用量与样本替换)
3. 固定 SDK 客户端接力 Go 到 TypeScript，并向 Magpie 的 `kimi/k3.1-pro` 发出两次实际请求。两次均返回 HTTP 200 和 `READY`。两种读者按非缓存输入、输出、缓存读、缓存写得到 `236 / 44 / 177 / 0`，与原始 SSE 一致。TypeScript 第一笔 429 来自回环，成功重试的用量计入会话。

`npm run lesson -- 36` 通过 4 项，`npm ci && npm run verify` 通过全部 166 项。Go 竞态检查和无 CGo 测试通过。固定发行包的 `usage-turns` 复跑通过，整轮规则与会话累计各自使用先前的验收口径。

固定发行包的 `contextPressure` 版本 6 已验证独立计数和窗口。一次合成回复报告提示用量 1050，后续追加使预测值从 1121 增至 1383，匹配的压缩替换使它降到 787。服务端最近一次报告的提示用量仍是 1050。切到未知窗口的路由只省略容量字段，保留预测。 [原版上下文压力投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L169)

## 第 37 阶段

1. 固定发行包 `context-pressure` 验证 21 个事件检查点、相邻声明冲突和实际 SDK `/compact`。固定回环请求中最近提示用量保持 1600，预测从 1611 降至 254。
2. Go 和 TypeScript 新增 `usage --pressure <session>`。从同一份只读快照取最近提示侧用量、基准之后的表层估价和最新窗口，验证未知窗口、残行和两方向原生压缩恢复。新摘要和裁剪都用原始事件结构写价格。带特殊字符的图片名曾多计 4 个 token，修复后两端的计数都与夹具一致。Go 也能为带对象字段的未知扩展块估价。 [第 37 阶段实验](labs/sdk-parity.md#32-上下文压力与压缩后的预测)
3. 固定 SDK 客户端通过 Magpie `kimi/k3.1-pro` 完成三次普通请求及一次摘要。两种读者与原版对同一日志的投影一致。压缩前后的预测为 1210 和 13，最近提示用量为 1190。实际转发以纯文本模式运行，摘要输出上限设为 4096。

`npm run lesson -- 37` 通过 4 项，`npm ci && npm run verify` 通过全部 170 项。Go 竞态检查和无 CGo 测试通过。

## 第 38 阶段

1. 固定发行包的 `contextBreakdown` 版本 7 验证 15 个事件检查点及两种冲突分支。用实际 SDK `/compact` 验证系统、工具估价维持 `16 / 306`，消息从 1486 降至 129。 [原版分类投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/breakdown-projection.ts#L144)
2. 两端新增 `usage --breakdown <session>`，复用原始结构估价和事件快照。系统提示改写使用旧节点的实际序号，压缩使用 `shadowedSeqs` 明确移除覆盖的系统节点。工具目录由最新请求头定价，空目录归零。未知会话返回三项零值，残行不影响已提交视图。 [第 38 阶段实验](labs/sdk-parity.md#33-把上下文拆成三个计数)
3. Magpie `kimi/k3.1-pro` 的新一轮四次请求全部通过。实际转发移除了工具调用字段。相同课程日志在 Go、TypeScript 和固定发行包投影中一致。压缩令消息估价从 1562 降至 376，由 TypeScript 接手后增至 485。系统和工具估价保持 `16 / 202`。
4. 第二次压缩能从编号较新的摘要开始，覆盖到编号较旧的尾部节点。Go 和 TypeScript 的早期实现按编号大小校验并误报 `session_corrupt`。修复后，同一八步事件回放中三方分类读数和预测一致。

同一随机种子生成的 24 份合成日志包含 273 次替换。TypeScript 逐事件比较 2697 个状态，两种 CLI 各读取 24 份最终日志，均与固定发行包一致。固定源码的 token meter、请求路由估价及分类测试共 54 项通过，使用本地精简 Vitest 配置。

`npm run lesson -- 38` 两项通过，`npm ci && npm run verify` 在修复连续压缩后通过全部 172 项。Go 竞态检查和无 CGo 测试通过。原版 CLI 另用同一 Magpie 路由验证两次普通请求和一次摘要，三次均为 HTTP 200。原版的工具估价为 306，课程的工具估价为 202。两边原生请求头仍需逐项对照，模型实测使用纯文本转发。

固定发行包的 `tokenMeasurement` 版本 2 复现了请求估价差异。合成案例的原始回复是 `abcd`，最终落盘文本更长。原版将额外的 3 个表层 token 加在真实用量 50 上，两端当时均算成 50。第 39 阶段修复此计算。 [原版请求估价](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/index.ts#L151) · [原版测量状态](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/measurement-projection.ts#L44)

## 第 39 阶段

1. 先在两个实际 SDK 进程复现。相同持久回复在流改短后应得到 2098，压缩阈值为 2097。旧算法在两个恢复方向都得到直接请求，预期的摘要用例失败。修复后两方向均在下一步前完成摘要，未改写的对照组因用量为 2095 直接请求。
2. 两端用助手之前的表层、组装后的 provider 回复和匹配的请求头计算基准。原始流组装用首个 `block-end`，支持仅有分片的块，并按 `max-tokens` 丢弃工具块。原版固定发行包与 Go、TypeScript 对照六组测量，总值依次为 `53 / 40 / 48 / 50 / 30 / 30`。改请求头或用量无法支撑基准时采用当前估价。 [第 39 阶段实验](labs/sdk-parity.md#34-从原始回复重建压缩基准)
3. 压缩触发、保留量和摘要前估价从同一份节点结构价格出发，图像沿用当前路由和卸载策略替换为请求价格。提前压缩、模型切换及图片估价的定向回归共 14 项通过。原版主机侧的测量检查点、逐节点测量接口和文件块价格仍待实现。
4. Magpie 路由 `kimi/k3.1-pro` 真实返回首轮用量 2731。把阈值设为 2732，按原版测量把受控流改写后的估价抬到 2756。TypeScript 接手 Go 会话后先生成摘要，再发下一次请求。三次均返回 HTTP 200 和终止用量。这轮使用纯文本转发，摘要输出上限为 4096。

`npm run lesson -- 39` 通过 3 项，`npm ci && npm run verify` 通过全部 175 项。Go 竞态检查和无 CGo 测试通过。

固定发行包与两端分别启动默认 `sdk-minimal`，读实际请求头及回环的 HTTP 工具目录。原版登记 `bash`、`read_image`，估价 306。课程两端当时登记 `catalog_status`、`catalog_total`、`read_image`，估价均为 202。原版另外跑了五次真实本地 `bash` 工具回环，同一会话跨回合保留工作目录和环境变量，另一个会话使用独立 shell，退出码 7 写入文本尾部且 `is_error` 为 `false`，下一次工具调用仍保留原状态。第 40 阶段据此更改默认目录，补上会话级 Bash。 [原版 SDK 装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L144) · [原版持久 Bash 工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L417)

## 第 40 阶段

1. 两端原生 POSIX SDK 默认工具改为 `bash`、`read_image`，走同一目录和执行限制。固定版及两端实际 `request/header` 与 HTTP 请求的 schema 逐字段一致，工具估价为 306。课程 SDK 测试显式设 `DSH_PROFILE=default` 保留目录工具。
2. Go 和 TypeScript 用会话所有的真实 PTY 运行 Bash。固定发行包和两端共享普通调用、目录和环境变量延续、会话隔离、非零状态、TTY 检测、组合引号和换行、退出及重新创建的用例。固定版普通探针通过 8 个命令和 16 个请求。
3. 配置补丁覆盖超时、输出上限和描述，省略描述时恢复到插件自己的短描述。固定版补丁探针通过 3 个命令和 6 个请求，工具估价为 194。三方定向测试覆盖 UTF-16 剪裁及超时回填部分输出、刷新 shell。原版终端屏幕和交互输入就绪的完整模型、Windows PowerShell 仍待跟进。 [第 40 阶段实验](labs/sdk-parity.md#35-默认工具目录与持久-bash)
4. 固定版、Go、TypeScript 通过 Magpie `kimi/k3.1-pro` 完成由真实模型发起的 `bash` 调用。回环只转发符合夹具的命令，模型接收真实 Bash 文本和退出码后继续。六次实际 HTTP 200，三方均返回 `READY`。

固定发行包在此 Intel Mac 上执行包含字面 emoji 的两个命令时分别卡在工具调用和超时结算。共享夹具通过 Bash 八进制转义产生同样的 Unicode 输出，分别验证代理对剪裁和多行输出。交互输入、屏幕控制序列及更广平台行为继续按原版终端服务独立验证。

`npm run lesson -- 40` 通过 4 项，`npm ci && npm run verify` 通过 179 项。Go 竞态及无 CGo 测试通过，带竞态检测的 CLI 另复跑了两项真实 PTY 契约。固定源码的 Bash 工具、终端缓冲、控制序列和会话测试共 106 项通过。固定 SDK 客户端及 `run 'report 3'` 教学入口均复验通过。

## 第 41 阶段

1. 相同 `printf 'OLD\rNEW\n'` 在原版的工具结果中是两行。新增双端契约复现此前 Go 和 TypeScript 将回车删除并拼成 `OLDNEW` 的差异。
2. 双端在 PTY 数据分块间延续状态，将独立回车和 CRLF 规范成换行，并先滤掉 CSI、OSC、短逃逸和 BEL，再计算输出截断。退格仍回传到模型。用八万位数字的 OSC 标题验证这段数据不会占用可见文本的保留空间。
3. `persistent-bash-output` 在固定发行包通过 5 个命令、10 次请求，`npm run lesson -- 41` 在 Go 和 TypeScript 分别验证同一组结果。既有普通 Bash 与超时模式复跑通过。Go 竞态、无 CGo 和带竞态检测的 CLI 定向测试通过，固定原版终端相关源码测试 106 项通过。
4. 固定发行包、Go 和 TypeScript 经 Magpie 的 `kimi/k3.1-pro` 各运行一次由模型发起的 Bash 回环。一共六次 HTTP 200。模型在收到相同的两行文本和退出码后回复 `READY`。 [第 41 阶段实验](labs/sdk-parity.md#36-从终端数据到工具结果)

`npm ci && npm run verify` 通过 181 项。Go 的 Linux amd64 和 Windows amd64 无 CGo 交叉构建通过，本阶段实际 PTY 验证在 macOS 上运行。

后续差异已在三个进程复现。用在 PTY 内运行的短 Python 程序定位光标，再用标准和私有的光标位置查询、设备状态查询与两种设备属性查询读取终端回复。固定发行包五项均匹配，Go 和 TypeScript 五项均无回复，三方命令都正常退出。原版为每个会话维护独立的无界面终端，并经同一 PTY 回写协议数据。 [原版终端协议](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280)

另测回滚行上限。在 `EARLY` 与 `LATE` 之间分别打印 9,990 和 10,020 行。前一组都回传 `EARLY`。后一组原版先丢掉开头，再从最早保留行返回并附上丢失提示。两端仍保留 `EARLY`。 [原版回滚配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L100) · [原版结果提取](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L94)

## 第 42 阶段

1. 双端改用会话级回滚缓冲，保留最近 10,000 行和 4 MiB 的已净化输出。工具按原版从尾部读 1,000 行或 256 KiB 的页，保持 UTF-8 边界，再按 `maxOutputChars` 裁剪。默认 PTY 尺寸与固定版同为 `40 160`。
2. 三方正常完成的 10,020 行命令都从第 `24` 行开始。在超长单行中，分页可以丢掉部分早期字节，同时从前一页找回起点。退出前未写出完成标记时，工具优先从回滚找起点，必要时回退到当前命令的临时缓冲，并保留截断证据。
3. 固定发行包的 `persistent-bash-scrollback` 模式通过 9 个命令和 18 次请求。两个 `npm run lesson -- 42` 用例复跑相同夹具，覆盖越过 4 MiB、切入 emoji 的 UTF-8 边界、退出重置及后续命令。Go 竞态、无 CGo 和带竞态检测的四个实际 Bash 契约通过。固定源码的终端相关测试 106 项通过。
4. Magpie `kimi/k3.1-pro` 通过固定版、Go、TypeScript 的真实 SDK 工具调用。将 `maxOutputChars` 设置为 32 后，模型收到第 `24` 行开头和截断提示。三方都回复 `READY`，六次请求均为 HTTP 200。 [第 42 阶段实验](labs/sdk-parity.md#37-长命令输出从哪里开始)

`npm ci && npm run verify` 通过 183 项。固定 SDK 客户端的兼容探针复验通过。Linux 和 Windows amd64 的无 CGo 交叉构建通过，本阶段实际 PTY 验证在 macOS 上运行。

当前 Bash 支持默认终端回滚参数。原版的自定义终端补丁、独立读接口、真实提示符与输入就绪检测、模拟终端协议回送和 Windows PowerShell 仍待对齐。

自定义 `terminal-bash` 补丁也已复现。原版以 `rows: 17`、`cols: 59`、`scrollbackLines: 12`、`scrollbackMaxBytes: 1024`、`maxReadBytes: 256` 启动。`stty size` 返回 `17 59`，在 `EARLY` 与 `LATE` 间写 18 行后，保留文本从第 `10` 行开始；远长于一页的输出保留 186 个正文字符。Go 与 TypeScript 都因 `invalid_config` 在启动时退出 1。 [原版配置字段](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L91)

## 第 43 阶段

1. Go 与 TypeScript 支持采用 `terminal-bash` 补丁指定 Bash 的可执行文件、启动参数、后端名、行列尺寸和回滚及读页上限。多份补丁中最后一组替换前一组，字段缺省时恢复默认值。`terminal-bash` 与 `persistent-bash` 分别配置后端注册名和 Bash 工具指定的名称。
2. 原版、Go 和 TypeScript 从实际进程读回 `17 59`、覆盖配置后的 `40 71` 及命名后端的 `19 72`。也核对 shell 的 POSIX 模式和 `TERM`、分页器环境。读页上限大于缓冲上限时，SDK 仍能初始化。请求无效或不存在的后端时，收到 `NO_BACKEND` 工具错误。
3. 最新读页缺少完整结束标记时，工具回填片段，不声明完成退出码。单行回滚下的第二个命令读到前一个命令设下的环境变量。64 字节页的夹具逐字核对被截短的标记和提示符，包括 UUID 样式。固定发行包七个模式 14 个命令、28 次请求通过。`npm run lesson -- 43` 的双端 14 项通过。
4. 通过 Magpie `kimi/k3.1-pro` 从固定 SDK 客户端分别启动原版、Go 和 TypeScript。模型在三方均发出 `stty size`，接收命名终端的 `19 72` 与退出码 0 后回复 `READY`。共六次 HTTP 200。 [第 43 阶段实验](labs/sdk-parity.md#38-补丁怎样改变子进程)

`npm ci && npm run verify` 通过 197 项。固定源码的终端配置、回滚、净化、会话、后端与 Bash 工具测试共 140 项通过。Go 竞态与无 CGo 测试通过，带竞态检测的 Go CLI 另通过 7 项定向契约。Linux 和 Windows amd64 无 CGo 交叉构建通过，本阶段的实际 PTY 验证在 macOS 上运行。

生命周期配置、真实前台交互就绪、终端协议回送、单独的终端读接口和 PowerShell 仍待对照实现。

终端协议的下一组差异已重新对照。用 PTY 内的 Node 改为原始读取，分两次写入每条查询。固定发行包在标准和私有光标查询、设备状态、主次设备属性、自动换行后的光标、宽字符及退格后的光标这八项都返回精确字节。Go 和 TypeScript 的所有查询都没有收到回复，三方的探针命令均正常退出。 [原版回送处理](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280)

## 第 44 阶段

1. 原始 PTY 数据也更新每个会话独有的 xterm 模拟器。Go 在读取循环将产生的回包写入原 PTY。TypeScript 在完成解析和排队写回后才结束工具捕获。两端继续使用文本净化器与回滚缓冲回填工具正文。
2. 原版 `persistent-bash-protocol` 的 12 个命令、24 次模型请求通过。Go 和 TypeScript 在相同契约中验证跨块等待、标准和私有回包、三种设备查询、自动换行、宽字符和退格。DEC 光标原点模式跨命令保留，在新会话恢复默认。旧实现的同一查询为 `PROBE_MISSING`。
3. TypeScript 使用与固定版原版相同的 `@xterm/headless` 6.0.0。Go 锁定原生 xterm 移植版，最低构建版本改为 Go 1.25，无 CGo 测试通过。Go 在部分 Unix PTY 上使用可轮询描述符，让重置能解除正在阻塞的读写。两端在前台程序不读取大量回包的探针中保留已输出文本并按时重置，随后均可执行下一条命令。 [工具和依赖对照](labs/sdk-parity.md#39-终端怎样把查询回给程序)
4. 使用 Magpie `kimi/k3.1-pro` 在固定原版、Go 和 TypeScript 运行真实 Bash 设备状态查询。前台程序核对 `ESC[0n`，三方把 `PROBE_MATCH` 和退出码 0 发回模型。六次请求均为 HTTP 200，三个会话均返回 `READY`。

`npm ci && npm run verify` 通过 199 项。第 40 至 44 阶段联合回归通过 24 项。固定原版源码的终端相关测试 140 项通过，Go xterm 自带的一致性测试 62 项通过。在 Go 1.25.0 上，Go 竞态检测、无 CGo 和带竞态检测的 CLI 定向测试通过，Linux 与 Windows amd64 无 CGo 交叉构建通过。PTY 实际验证在 macOS 上完成。

原版在超时中断前台程序后会继续读取一段终端输出。回包积压探针中，原版回传还包含被中断命令的完成标记。双端目前先采集现有输出并重置 shell，未对齐中断后的尾部。真实输入就绪、独立终端读接口和 Windows PowerShell 仍待实现。

用安装了 `SIGINT` 处理器的前台程序复现该差异。超时前先输出 `STARTED`，收到中断时输出 `INTERRUPTED` 并以 23 退出。原版回传保留两段文本、状态为 23 的结束标记和超时说明；前台改用原始模式后也能收到中断。Go 和 TypeScript 的现有超时结果仅包含中断前的输出。三个运行时均能在重置后执行下一条命令。 [原版中断与继续轮询](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L753)

## 第 45 阶段

1. 两端以 PTY 设备实际记录的前台进程组为目标发送 `SIGINT`。等输出收尾后再回填超时和重置终端。Bash 的真实提示符取代了命令包装器里的固定提示符。结束标记、提示符和控制协议回送各自可以跨多个读块。
2. 固定发行包的 `persistent-bash-interrupt` 模式通过 7 个命令、14 次模型请求。`npm run lesson -- 45` 在两端逐字对照相同结果。普通模式、原始模式的中断处理器分别留下状态 23 和 24；默认中断状态为 130；处理器继续等待时仍可采集其输出。Bash 内建命令中断时输出实际提示符。重置后没有读到旧环境。第 40 至 45 阶段联合回归通过 26 项。
3. 固定原版、Go 和 TypeScript 通过 Magpie `kimi/k3.1-pro` 发起真实的超时 Bash 工具调用。六次 HTTP 200，三方模型在读到包括 `INTERRUPTED` 和状态 23 的工具结果后均回复 `READY`。 [第 45 阶段实验](labs/sdk-parity.md#40-超时后什么时候重置)

`npm ci && npm run verify` 通过 201 项。固定原版终端相关源码测试通过 140 项。Go 的竞态检测、无 CGo 和带竞态检测的 CLI 定向测试通过，Linux 和 Windows amd64 无 CGo 交叉构建通过。实际 PTY 探针在 macOS 上运行。

尾部采集支持 `terminal-bash` 的 `idleSilenceMs` 和 `timeoutMs`。原版的所有前台输入就绪判定、终端服务完整的启动与单次发送生命周期、外部主动取消和 Windows PowerShell 仍待对照实现。

两条后续差异已用固定发行包和双端复现。SDK 主动关闭时，三方都等到前台夹具已经开始，并返回关闭应答；原版让原始模式下的夹具执行了 `SIGINT` 处理器，两个课程实现还没有这一步。另一个夹具在原始模式发送大量设备查询但不读回包。三个运行时均保留超时前的输出并能续跑，原版和 TypeScript 的处理中保留状态 130 的结束标记，本轮 Go 探针未收到它。 [原版 SDK 关闭](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L578) · [原版异步终端回包](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280)

## 第 46 阶段

1. 把两条差异写成三方共享契约。固定发行包的 `persistent-bash-backpressure`、`persistent-bash-shutdown` 和 `persistent-bash-eof` 均通过。修复前，Go 在写入积压回包时漏读超时尾部，Go 和 TypeScript 在 SDK 关闭及 EOF 时均直接拆掉 PTY。六项课程契约中有五项复现差异。
2. Go 通过单一 FIFO 保持终端输入顺序，独立的写循环等待可写，输出采集持续运行。两端在 SDK 主动取消时向前台组发送 `SIGINT`，收尾后关闭终端。三方的关闭过程从磁盘核对 `ABORTED`、`AbortError`、原调用 ID、来源事件序号和 `aborted`，每次只向模型发一次请求。`npm run lesson -- 46` 通过六项，第 40 至 46 阶段联合回归通过 32 项。
3. 固定原版、Go 和 TypeScript 通过 Magpie `kimi/k3.1-pro` 真实触发回包积压。六次 HTTP 200，三方模型读到状态 130 的尾部后均回复 `READY`。主动关闭也用同一路由验证。固定原版的首次探针在等待模型时达到本地四秒就绪限制，延长等待后通过。 [第 46 阶段实验](labs/sdk-parity.md#41-回包积压与-sdk-关闭)

`npm ci && npm run verify` 通过 207 项。固定原版终端源码测试通过 140 项，Go 竞态检测、无 CGo 测试和带竞态检测的 CLI 三项定向契约通过。Linux 与 Windows amd64 无 CGo 交叉构建通过。实际 PTY 测试在 macOS 上运行。

下一处差异已复现。让自定义 shell 在第一次启动时直接退出，或在首次提示符前保持静默；下一次启动恢复标准 Bash。固定原版分别回填 `TerminalError` 的 `STARTUP_EXITED` 和 `STARTUP_TIMEOUT`，模型侧 `is_error` 为 `true`。Go 和 TypeScript 分别回填命令退出和工具超时文本，`is_error` 为 `false`。三方都能在第二次调用重新启动并执行 `printf SYNTHETIC_FRESH`。夹具为启动设 1,000 毫秒、工具设 2,000 毫秒。 [原版启动就绪](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L313) · [原版启动清理](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L177)

## 第 47 阶段

1. 固定发行包跑五种 Bash 启动场景。每种在同一会话执行两次工具调用，共通过 10 个工具调用和 20 次脚本模型请求。修复前双端的 10 项契约有 8 项输出不一致。
2. 两端把启动就绪放在第一次命令写入之前。净化器从原始字节保留跨块提示符证据，结合 PTY 前台组和静默窗口。启动失败关闭 PTY，之后可重新启动。两端回填 `STARTUP_EXITED`、`STARTUP_TIMEOUT`，并保留工具总时限先耗尽时的文本错误及 `is_error`，该分支省略结构化错误码。`npm run lesson -- 47` 通过 10 项。
3. 固定原版、Go 和 TypeScript 经 Magpie `kimi/k3.1-pro` 发起真实调用。三方模型均读到启动退出错误后回复 `STARTUP_MATCH`，共六次 HTTP 200。 [第 47 阶段实验](labs/sdk-parity.md#42-bash-何时接收第一条命令)

`npm ci && npm run verify` 通过 217 项。固定原版源码的终端相关测试通过 140 项。Go 竞态检测、无 CGo 测试与带竞态检测的 CLI 五项启动契约通过。Linux 和 Windows amd64 无 CGo 交叉构建通过。PTY 实验在 macOS 上完成。

第 40 至 47 阶段联合回归通过 42 项。启动失败清理在下一轮仍有差异。让 shell 在就绪前挂起，收到 `SIGTERM` 后需要 180 毫秒写完清理记录。原版先发送 `SIGTERM`。`disposeGraceMs` 为 450 毫秒时完整记录，设为 60 毫秒时只记录收到信号。Go 在两种宽限下都没留下信号记录，TypeScript 记录 `SIGHUP`。三方都回填 `STARTUP_TIMEOUT`，并能在下一次调用重新启动。 [原版 SIGTERM 与 SIGKILL](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L346)

另用主动脱离终端的短时子进程复跑 450 毫秒宽限。三方均验证父和子进程已安装信号处理器。原版在工具返回前对子进程发送 `SIGTERM`，同时让父进程写完清理记录。Go 和 TypeScript 的子进程没有收到 `SIGTERM`。三方后续命令均通过。 [原版追踪并清理后代](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L273)

## 第 48 阶段

1. 固定发行包的四种 `persistent-bash-dispose-*` 模式通过 7 个工具调用及 14 次回环请求。长宽限让两个处理器写完，短宽限保留 `SIGTERM` 记录并迫使两个进程在结束处理前退出。还核对 SDK 关闭清理后台任务，以及父进程先退出时子进程仍可按已记录身份清理。旧版 Go 和 TypeScript 在前三种场景的六项契约均失败，旧版 Go 在父进程先退出用例也留下仍在运行的子进程。
2. 双端按进程 ID 和启动时间追踪后代，保留已记录的脱离终端进程。从后代到 shell 按配置执行 `SIGTERM` 与 `SIGKILL`。关停返回前检查退出状态。Go 的 SDK 并行清理独立会话。`npm run lesson -- 48` 通过八项。
3. 原版、Go 和 TypeScript 经 Magpie `kimi/k3.1-pro` 实际触发长宽限用例。六次 HTTP 200，三方确认父子进程已停止后向模型回填启动超时，模型均回复 `CLEANUP_MATCH`。 [第 48 阶段实验](labs/sdk-parity.md#43-bash-何时完成进程清理)

`npm ci && npm run verify` 通过 225 项。第 40 至 48 阶段联合回归通过 50 项。固定原版的终端与进程相关源码测试通过 206 项。Go 竞态检测、无 CGo 测试及带竞态检测的 CLI 四项清理契约通过。Linux 和 Windows amd64 无 CGo 交叉构建通过。实际 PTY 测试在 macOS 完成。

下一处差异在 macOS 复现。夹具写出 `OSC 133;D;0` 标记及 `ds`，等一秒再启动交互 Bash。固定原版在 `promptTailGraceMs: 0` 时会提前写入初始化指令，夹具退出后原版回填 `INIT_REJECTED`。设为 1,000 毫秒时，原版等待完整提示符并成功执行工具命令。把 `ds` 改成失配的 `dsX` 后，原版在 1,000 毫秒配置下也会提前写入。Go 和 TypeScript 在半个提示符的两种设定下都提前写入。三方下一次调用均恢复。 [原版提示符尾部宽限](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L588) · [原版初始化指令验收](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L276)

还验收了两条配置错误。原版在 `handoffGraceMs` 小于 `pollIntervalMs`，或非零 `promptTailGraceMs` 小于 `pollIntervalMs` 时回填 `NO_BACKEND`，没有启动夹具。Go 和 TypeScript 当前仍启动夹具并尝试写入。 [原版轮询配置校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L136)

同一宽限也影响运行中命令的结算。命令执行完毕后，夹具的提示符函数先输出控制标记及 `ds`，等待 800 毫秒写入完成文件，再输出 `h> `。三方均得到工具正文。宽限设为 1,000 毫秒时，原版在完成文件写入后向模型发出工具结果。Go 和 TypeScript 回填时文件尚未写入。 [原版复用提示符判定](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L574)

## 第 49 阶段

1. 固定发行包跑九种 `persistent-bash-readiness-*` 模式，共 14 个工具调用及 28 次回环模型请求。旧版双端 18 项契约中的 16 项失败。两条零宽限运行中命令的基线用例已通过。
2. 两端复用同一提示符判定处理启动、独立的初始化发送、命令收尾及中断。控制标记与 `dsh> ` 可跨块到达。检测到已失效的 `dsX` 时取消尾部宽限，前台切换宽限继续生效。初始化退出或发送超时回填 `INIT_REJECTED`，随后可以重新启动。同一轮询配置的非法组合回填 `NO_BACKEND`。`npm run lesson -- 49` 通过 18 项。
3. 固定原版、Go 和 TypeScript 经 Magpie `kimi/k3.1-pro` 真实执行运行中命令的长宽限用例。三方在提示符函数写入完成文件后才把工具结果转发给模型，模型均回复 `PROMPT_MATCH`，共六次 HTTP 200。 [第 49 阶段实验](labs/sdk-parity.md#44-半截提示符如何影响就绪)

`npm ci && npm run verify` 通过 243 项。第 40 至 49 阶段联合回归通过 68 项。固定版原版终端与进程源码测试通过 206 项。Go 竞态检测、无 CGo 测试及带竞态检测的 CLI 九项提示符契约通过。Linux 和 Windows amd64 无 CGo 交叉构建通过。实际 PTY 测试在 macOS 完成。

下一处差异已用实际 PTY 复现。工具命令打印 `BEFORE_EXEC` 后用 `exec` 替换交互 Bash，旧 shell 来不及写命令结束标记。固定原版确认完整提示符已重新出现，回填 `BEFORE_EXEC\ndsh> `，第二条命令还可以读到之前导出的值 `continued`。Go 和 TypeScript 继续等待命令结束标记，超时后重置终端，下一条命令读到 `missing`。 [原版在 stdin 就绪时回填部分输出](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L388)

直接向夹具的当前 Bash 发 `SIGINT` 也会省略结束标记。原版使用重新出现的提示符回填 `BEFORE_SELF_INT\n\ndsh> `，两端当前超时并重置。前台 Node 子进程输出完整的仿真提示符后继续运行时，三方都等到了工具总时限。该用例还存在超时正文采集差异，原版只回填子进程打印的文本和提示符，双端继续收尾并带上状态 130。 [原版提示符与前台组要求](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L574)

另让前台子进程打印仿真提示符，600 毫秒后打印 `CONTINUED` 并写入完成文件，再过 250 毫秒退出。三方都在文件写入后回填 `FOREGROUND\ndsh> CONTINUED\n[Command finished with exit code 0]`。这条用例可以验证改动在真实 shell 提示符缺少结束标记时提前返回，同时继续等待本用例的前台子进程。 [原版按 stdin 就绪回填部分输出](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L385)

还用 12 行终端回滚重复 `exec` 用例。命令超过回滚上限后再次出现完整提示符，原版从当前发送的临时缓冲取回 `EARLIEST` 和全部 60 行，同时保留剪裁提示。双端超时结果也含这些行，另外回填超时和重置说明。 [原版部分输出回退](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L111)

## 第 50 阶段

1. 固定发行包跑五种 `persistent-bash-partial-*`，共 7 个工具调用及 14 次回环模型请求。旧版双端 10 项契约中的 8 项失败。前台子进程用例在改动前后均通过。
2. 双端在读到结束标记之前即可观察 shell 的受控提示符。确认 `stdin_read` 后回填已有输出并保留 PTY。静默与单次发送超时使用空发送重新判定。回滚截断时仍使用临时捕获。`exec` 和 Bash 自身收到 `SIGINT` 后的下一条命令都能读出此前导出的变量。`npm run lesson -- 50` 通过 10 项。
3. 固定原版、Go 和 TypeScript 经 Magpie `kimi/k3.1-pro` 在同一会话发起两次真实 Bash 工具调用。模型先收到 `exec` 前的部分输出，再从替换后的 shell 读到此前导出的 `continued`。三方均回复 `PARTIAL_MATCH` 和 `STATE_MATCH`，共十二次 HTTP 200。 [第 50 阶段实验](labs/sdk-parity.md#45-没有结束标记时如何回填)

`npm ci && npm run verify` 通过 253 项。第 40 至 50 阶段联合回归通过 78 项。固定版原版终端与进程源码测试通过 206 项。Go 竞态检测、无 CGo 测试及带竞态检测的 CLI 五项部分输出契约通过。Linux 和 Windows amd64 无 CGo 交叉构建通过。实际 PTY 测试在 macOS 完成。

下一处输出差异已在实际 PTY 复现。把回滚限制为 4 行，把单次读取限制为 256 字节。命令分三段输出 `EARLIEST`、`MIDDLE` 和 `LATEST`，每段附加 100 个 ASCII 字符，每两段间隔 280 毫秒，静默窗口设为 150 毫秒。末尾用 `exec` 换回交互 Bash。原版在有增量输出的各轮间累加捕获，三段均回填。双端用整条命令的单一尾部缓冲，回填时已丢失 `EARLIEST`。三方仍带剪裁提示。 [原版累加单次发送输出](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L338) · [原版每次发送的缓冲](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L166)

把段间隔改为 350 毫秒、静默窗口改为 100 毫秒，期间出现没有增量的空发送。原版最终只回填 `LATEST`，双端仍保留 `MIDDLE`。另用单段超过 256 字节的夹具验证每轮剪裁，原版回填剪裁过的首段和下一段，首段剩 255 个 `0`，双端首段剩 142 个 `0`。 [原版增量与空发送的回退分支](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L338)

在三段均有增量的用例中把 `maxOutputChars` 限为 12。原版的可见正文为 `EARLIEST\n000`，双端为 12 个 `0`。三方仍显示剪裁提示。该用例同时暴露了缓冲拼接的差异和截断使用的起点。 [原版最终剪裁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L166)

## 第 51 阶段

1. 跨轮捕获的四种原版差异在旧双端共 8 项失败。正式夹具改用相同 PTY 的 shell 退出路径检验无结束标记回退，用更宽的静默间隔避免输出碰到两次发送间的暂停。四种夹具在原版连续通过四轮。
2. 双端为单轮缓冲设字节限额，非空轮追加，空轮替换，保留累计截断标记。单次发送暂停期间继续收回滚及解析标记，保留终止和超时路径。专项 8 项通过。此阶段全量门禁通过 261 项，原版 PTY 和进程源码测试 206 项通过。Go 竞态、无 CGo 测试以及 Linux 和 Windows amd64 无 CGo 交叉构建通过。
3. Magpie `kimi/k3.1-pro` 三方执行了交互 Bash 替换版和状态 7 退出版的三段输出夹具。每版模型收到逐字一致的结果，均回复 `BUFFER_MATCH`，共十二次 HTTP 200。 [第 51 阶段实验](labs/sdk-parity.md#46-空发送怎样改变回填)

## 第 52 阶段

1. 固定原版接受两个握手字段。用相同的插件补丁和 stdio 夹具确认原版能并发发出问题、接受倒序答复并在关闭时通知挂起的宿主。旧双端在握手和提问插件启动上共 4 项失败。
2. 双端实现宿主回复的关联和取消，按问题 ID 校验答复。模型收到普通工具结果，拒答、无效答复和宿主失败保留各自的错误正文及事件元数据。省略宿主能力时回填 `NO_PROVIDER`。缺失 `questions`、嵌套选项字段类型错误和空问题列表在出站前结算。审批开关的布尔验证已对齐，实际审批请求留作单独对照。
3. 官方 TypeScript SDK 用 `onUserQuestion` 连接三方，并从 Magpie `kimi/k3.1-pro` 拿到真实的 `ask_user_question`。三方将相同合成答案送回模型，模型均回复 `HOST_MATCH`，共六次 HTTP 200。 [第 52 阶段实验](labs/sdk-parity.md#47-模型提问怎样交给-sdk-宿主)

最终的 `npm run lesson -- 52` 通过 4 项，固定发行包运行相同契约通过 2 项。 `npm ci && npm run verify` 通过 265 项，包含 100 小课编号和链接检查。Go 的第 51、52 阶段竞态运行共通过 6 项，Go 单元竞态、无 CGo 测试和 Linux、Windows amd64 无 CGo 交叉构建通过。固定原版的 SDK 问答与审批源码测试通过 72 项。

固定原版的工具审批已经复现。用同版本 `hooks-claude-code` 在 `PreToolUse` 为 Bash 返回 `ask`，再由官方 SDK 接收 `approval/request`。同一会话依次收到批准、拒绝、取消和无效答复。只有 `allowed-once` 使工具写入夹具文件；后续调用逐次审批。四次均观察到 `tool/call → approval/asked → approval/decided → tool/result`。拒绝和取消各自回填 `APPROVAL_REJECTED` 与 `APPROVAL_CANCELLED`，无效答复回填 `APPROVAL_UNAVAILABLE`。在策略 `never` 和未开启宿主审批两个用例中，原版均未请求宿主，前者以 `rejected` 审计，后者以 `unavailable` 审计。双端仍待接入预执行审批和审计。 [原版工具门禁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L524) · [原版审批审计](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts#L243)

接入前的 Go 和 TypeScript 均在审批和 hook 补丁上返回 `invalid_config`。固定原版的工具管线、审批策略和 Claude Code hooks 的五组源码测试通过 231 项。

## 第 53 阶段

1. 加入同一组原版发行包与双端 CLI 契约。固定原版通过 3 项，接入前双端 6 项均在初始化前失败。测试让 hook 接收原版形状的 stdin，并在同一会话用本地文件变化验证一次性许可。
2. 双端接入 `PreToolUse` 命令 hook、`approval/request`、一次性许可和审计事件。审批复用第 52 阶段的宿主 RPC 关联。读取原版磁盘确认，关闭 SDK 时尚未收到答复的审批结算为 `unavailable`，工具错误为 `APPROVAL_UNAVAILABLE`。双端应用相同结算并通过重开会话测试，恢复时不会重新请求宿主或执行遗留调用。 [第 53 阶段实验](labs/sdk-parity.md#48-一次审批怎样放行工具)
3. 真正的官方 SDK 通过 Magpie `kimi/k3.1-pro` 连接三方。各跑一次批准和一次拒绝，共 6 个审批结果和 12 次 HTTP 200。三方均在工具执行前请求宿主，模型均收到对应的回填并回复 `APPROVAL_MATCH`。

## 第 54 阶段

用原版和双端的真实 SDK 进程确认，宿主拒绝时原版与双端都先回填审批错误，即使 Bash 参数有误。宿主许可后，原版区分缺少 `command`、错误类型和空命令，额外字段也不会阻止合法命令。旧双端的第 54 阶段 2 项均失败。

双端细化获批 Bash 的参数诊断。工具回填正文保留具体原因，SDK 事件仅携带原版的错误类和代码。加入 U+FEFF 输入验证 Go 和 TypeScript 的空白行为。第 54 阶段双端通过 2 项，固定原版通过 1 项。 [第 54 阶段实验](labs/sdk-parity.md#49-批准之后怎样验证参数)

用测试代理只在发给模型的 schema 中声明 `lessonNote`，三方经 Magpie `kimi/k3.1-pro` 均接收带该字段的工具调用并执行获批命令，共六次 HTTP 200。较早使用默认 schema 的尝试，Kimi 偶尔会省略额外字段。

最终 `npm ci && npm run verify` 通过 273 项。固定发行包的第 53、54 阶段共通过 4 项。双端专项分别通过 6 项和 2 项。第 52 至 54 阶段的 Go 竞态运行通过 6 项，Go 单元竞态、无 CGo 测试及 Linux、Windows amd64 交叉构建通过。

## 第 55 阶段

固定原版用 `tool-ask-user` 的 `mode: timed` 和 `timeout: 1` 跑通限时提问。专项契约在旧双端均失败，原因是两端都拒绝该配置。实现后通过同一契约，核对默认时限、覆盖、无限等待、没有宿主、宿主取消和错误、参数验证及迟到答复的处理。 [第 55 阶段实验](labs/sdk-parity.md#50-提问超时后怎样继续)

第二轮契约在关机后读取会话日志，发现旧结算写通用 `ABORTED`。补齐原版的 `UserQuestionError / ASK_ABORTED`，分别检查有宿主和没有宿主时的错误正文、取消通知及 `turn/end`。最终专项中原版通过 1 项，Go 和 TypeScript 通过 2 项。官方 SDK 经 Magpie `kimi/k3.1-pro` 验证三方各一轮及时答复和一轮超时，共 6 个完成回合与 12 次 HTTP 200。

另用官方客户端和合成模型逐一重启三种运行时。恢复动作本身没有请求模型或宿主，下一条提示照常带出完整的 `pending` 工具结果。固定源码的四组限时提问测试共通过 99 项。Go 单元竞态、无 CGo 测试及 Linux、Windows amd64 交叉构建通过，带竞态检测的 CLI 跑过 6 项提问和审批契约。

`npm ci && npm run verify` 通过 275 项。

## 第 56 阶段

固定发行包的 `session/resume` 会分别诊断未知字段、空权限参数和缺少权限预设服务。旧 Go、TypeScript 在同一契约上失败。双端更新 SDK 校验，保留本地会话 ID 的存储约束。使用临时历史检验各错误均在恢复前返回，普通恢复也不会请求模型。固定原版专项通过 1 项，双端专项通过 2 项。 [第 56 阶段实验](labs/sdk-parity.md#51-恢复前怎样检查权限参数)

用固定原版加载权限预设与沙箱插件，观察两个临时预设之间的切换。初始会话先记录预设、沙箱模式和审批策略。恢复指定另一个预设时，写入新预设和发生变化的审批策略，未改动的沙箱模式沿用旧值。这个探针只验证原版迁移路径与落盘。双端实际权限预设和沙箱执行仍待接入。

通过官方 SDK 和 Magpie `kimi/k3.1-pro`，三方先保存一段合成文本，再在新进程中拒绝三个非法恢复请求并正常恢复。恢复本身未请求模型。随后模型均能从历史读回原文本，共 6 次 HTTP 200。

固定原版的 macOS 沙箱探针使用两个临时预设。只读模式中同一条 Bash 命令未能写出夹具文件，恢复为工作区可写后，工作区内的文件内容与预期一致，工作区外的同级夹具仍未创建。测试目录建在仓库忽略的构建目录内，避免平台临时目录规则影响结果。两个 Bash 结果都走普通工具回填，拒绝通过命令输出和文件是否存在确认。双端还没有这条执行路径。 [原版 PTY 的沙箱策略](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L204)

固定源码的 SDK 恢复、权限联动和预设服务三组测试共通过 57 项。

最终 `npm ci && npm run verify` 通过 277 项，包含 100 小课的编号、动手步骤和链接检查。固定版官方 SDK 客户端也通过文本和图片、工作目录、原生命令及 Go → TypeScript → Go 的跨语言接力验证。最新 Go 竞态单测及 Linux、Windows amd64 无 CGo 交叉构建通过。

## 第 57 阶段

固定发行包的 macOS 契约通过 1 项。旧双端收到同一份权限补丁后在 SDK 握手前退出，2 项契约均失败。两端接入预设目录、默认设置、恢复时显式覆盖以及按会话回放三类权限事件。未知预设在打开会话前返回。关闭并重启后省略覆盖参数，沿用旧模式和策略。 [第 57 阶段实验](labs/sdk-parity.md#52-权限预设怎样约束-bash-写入)

两端创建受限 PTY 时交给 macOS 内核判定文件写入。三方对照只读拒绝、工作区写入成功、通过符号链接写入工作区外被拒绝，以及同一进程中新会话继续使用默认只读。两端阶段契约通过 2 项。官方 SDK 经 Magpie `kimi/k3.1-pro` 让三方各执行两轮 Bash，实测输出对应的写入或拒绝标记，共 6 个完整回合和 12 次 HTTP 200。固定源码的恢复与权限联动三组测试通过 57 项，最新 Go 竞态单测及 Linux、Windows amd64 无 CGo 交叉构建通过。

另用合成模型和 `PreToolUse` 验证同一个 Bash 调用。原版和双端在 `ask` 下向宿主请求一次批准并执行工具。恢复为同一沙箱模式、审批策略为 `never` 的预设后，在下一次执行及再次恢复时都直接拒绝，宿主没有收到审批请求。课程会话验证 Go → TypeScript → Go 与 TypeScript → Go → TypeScript 两种交接，共三组、九个回合。

旧会话对照增加了两种磁盘状态。只写过工作目录变更的会话在原版和双端都能用显式预设恢复。只查过工作目录时，原版重启后查不到会话，课程会保存目录头。首次实现错误地对仅有目录头的旧会话重用默认预设，两个专项均复现工作区文件未写出。两端现按显式预设结算后再启动 Bash。

独立配置沙箱策略时，额外授予的物理目录可以写，未授予的同级目录写入失败。把配置中的额外目录换成符号链接后，三方均在命令执行前拒绝，工作区也没有产生夹具文件。固定源码的沙箱策略及本地后端三组测试通过 77 项。

旧会话修正后的 `npm run lesson -- 57` 通过 2 项，固定原版专项通过 1 项。重新执行 `npm run verify`，279 项全部通过，包含 100 小课检查。带竞态检测的 Go CLI 也通过最终版权限契约，固定版官方 SDK 客户端跨语言回归通过。

Linux、Windows 进程沙箱、同一活会话切换预设和其它文件执行入口继续对照。目前 Go 与 TypeScript 的沙箱 Bash 实机证据来自 macOS。

固定原版的活会话对照已复现。仅有 `/permission` 的 SDK 查询按普通提示执行。带显式预设名的查询由原生命令路由，中文 `/权限` 也可用。持久 PTY 打开后，尝试换沙箱模式会在 JSON-RPC 返回 `-32603`。原版先写预设身份，再在沙箱检查处拒绝，旧沙箱仍生效。保持沙箱模式的预设可以更新审批策略，重复相同预设不补写设置。下一笔模型请求携带一条实际发生的审批策略切换消息。让 Bash 退出后再次请求原先被拒绝的切换，原版接受并写入新沙箱模式。 [原版 SDK 命令识别](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-input.ts#L14) · [原版终端模式检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L37)

## 第 58 阶段

旧双端收到带 `commands` 的补丁后在 SDK 握手前退出，两项专项都复现。双端新增 `session/query` 的权限命令路由，共用已有原生命令回执和完成通知。固定原版和双端通过同一份进程契约，验证英文、中文、普通提示回落、未知预设和图片附件错误。 [活会话权限实验](labs/sdk-parity.md#53-活会话怎样切换权限预设)

用回环服务卡住模型请求，在 Bash 调用到达前切换到工作区可写。三方实际写出夹具。持久终端占用时，切换沙箱返回 `-32603`，同时记录尝试的预设名和命令错误。只改变审批策略时，下一次模型请求只收到一条 `user-approval` 提示。退出终端后可以切回只读。正常关机清掉尚未入模的提示，已落盘的只读模式在重启后仍阻止写入。

通过官方 SDK 和 Magpie `kimi/k3.1-pro` 在三个运行时各完成两轮。第一轮执行实际 Bash 并读回夹具，第二轮在活会话切换审批后确认模型收到新提示，共 9 次 HTTP 200。固定原版的查询路由、权限和命令四组源码测试共 145 项通过。

另在三种运行时读到审批提示的队列事件落盘后发送 `SIGKILL`。重启并输入新提示，三方均从已落盘队列取得一条审批提示。只等原版命令回执就立即强杀的一次实测没有回放该提示，因此使用磁盘事件作为强杀时机。带竞态检测的 Go CLI 通过第 53、57、58 阶段共 5 项契约。固定官方 SDK 客户端回归和 Linux、Windows amd64 Go 交叉构建通过。

`npm run lesson -- 58` 两端专项通过 2 项，固定发行包专项通过 1 项。按 `npm ci` 重装后执行阶段门禁及 `npm run verify`，全量 281 项通过，包含 100 小课检查。

下一项固定原版对照是目标命令与自动回合。回合上限设为 2，`/目标` 创建后自动发送两次带稳定目标 ID、修订号和轮次的模型请求。达到上限时落盘 `goal/change` 的 `block`，查询完成通知以错误结算，保留最后一次模型正文。模型通过 `get_goal` 获取当前修订号后，可以用 `update_goal` 完成该目标。过期修订号被拒绝，正确修订号在第一轮完成并送出收尾回复。恢复尚未结束的目标时，原版显示 `active` 与 `disarmed`，直到显式 `/goal resume` 才自动发请求。 [原版 SDK 目标对照](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/tests/goal-parity.spec.ts#L74) · [原版回合停止](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/goal-round-driver/src/index.ts#L182) · [原版目标工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/index.ts#L236)

## 第 59 阶段

旧课程双端收到目标插件补丁后在握手前退出，同一份测试在固定发行包通过。Go 和 TypeScript 分别接入目标折叠、命令分发和自动回合调度。通过 SDK 实测创建、暂停、编辑、清除和显式恢复。恢复读出已持久化的活动目标，重新授权前模型请求为零。 [目标回合实验](labs/sdk-parity.md#54-目标怎样自动推进及恢复)

将上限设为两轮。达到上限时写入 `round-limit`，最后一次模型回复送回原查询。对照原始实现，补上第二轮请求头序列的独立断言，补齐之前两端均失败。验证过期修订号后正确修改，同一自动回合内四次模型请求分别读状态、收过期提示、执行完成和收尾。原版测试中一轮的判定来自 `user/message.source`，双端依同样的事件计数。

用固定版 SDK 客户端启动三个进程，统一把请求转发至 Magpie 的 `kimi/k3.1-pro`。三方均由真实模型调用 `get_goal` 和 `update_goal`，随后看到 `<goal_complete>` 并写出 `2 + 3 = 5`。三个查询都以 `completed` 结束，共 9 次 HTTP 200。测试使用合成算术目标。

补测已完成和已达到上限的会话。Go 和 TypeScript 各从另一端的日志恢复状态和轮次，两次均没有额外 HTTP 请求。第 59 阶段首次全量 `npm run verify` 共 283 项通过。

## 第 60 阶段

固定原版先通过挂起请求对照。旧 Go 和 TS 都在 `/goal clear` 后提前关闭原模型连接。两端改用按命令 ID 及目标 ID 保存首次终态的观察记录，把目标变更与当前回合的取消拆开。

清除后立即替换目标时，旧请求仍交付 `OLD_FINAL`，旧查询先以 `aborted` 结算。第二个请求达到输出上限时，新查询收到 `error` 和 `NEW_PARTIAL`，当前目标仍活动但失去自动授权。另用独立会话主动暂停，三方在 HTTP 层都中断连接，在 SDK 回合末尾记录 `aborted / user`。 [目标查询结算实验](labs/sdk-parity.md#55-目标被清除或暂停时怎样结算查询)

第 60 阶段以固定 SDK 客户端和 Magpie `kimi/k3.1-pro` 复跑输出上限。三方各收到一次 HTTP 200 和 `max_tokens`，完成通知为 `error`，目标保持 `active / disarmed` 和 1/2 轮。

## 第 61 阶段

固定原版先通过自动回合的工具权限及阻塞契约。旧两端在未授权且引用过期的暂停请求中返回了 `GOAL_STALE_REVISION`。改为先检查当前已入模来源，再处理目标引用。直接用户操作与目标自动回合分别授予所需权限，自动回合检查目标 ID、修订号和轮次。相同的阻塞请求在第一轮拒绝，在第二轮持久化为 `model-reported`，下一步才写收尾正文。 [目标工具权限实验](labs/sdk-parity.md#56-目标工具怎样区分人的指令与自动回合)

第 59–61 阶段的专项门禁各通过两个课程实现及一个固定发行包契约。Go 竞态构建通过这三项契约，Linux 与 Windows amd64 交叉构建也通过。固定版 SDK 客户端回归验证了两端的目录、图片、原生压缩命令和 Go → TypeScript → Go 会话恢复。

首次全量 `npm run verify` 有 286 项通过，唯一失败是第 50 阶段的 TypeScript Bash 重轮询。夹具收到 `LATE` 后仍走到工具超时。四次单项复跑均通过，固定原版使用同一夹具也返回预期输出。第二次完整运行通过全部 287 项，包含 100 小课检查。尚无稳定复现。

该阶段结束时，回环确认了下一处差异。启用目标工具会注册 `tool:goal` 系统提示片段，让模型看到配置的连续轮次门槛，当时双端发出的请求缺少该片段。 [原版策略片段](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/index.ts#L186)

原版跨重启把门槛从 2 调到 4，第二次记录同名片段，顺序仍为 2400，并带替换说明。`deepseek-v4-pro` 将两段合入顶层 `system`，`deepseek-flash` 保留初始片段在顶层，更新随会话历史发送。在第三个进程省略 `tool-goal` 时均未新增系统事件，原会话里的提示仍按各自路由投影。这个探针覆盖跨进程配置变化，活进程卸载仍待对照。

固定源码的 `system-prompt` 和 SDK `query-activity` 五组测试共 188 项通过。它们补足插件注册与卸载、作用域和查询观察的原版证据，课程实现已覆盖的行为仍以三方契约为准。

## 第 62 阶段

固定发行包的跨进程对照通过，旧两端首条系统事件缺少 `tool:goal` 片段，两项均失败。Go 与 TypeScript 改为按名称保留已经入场的内容，提交新增或变更的片段，并在压缩后从当前配置重建。对照初次发送、门槛变更、插件省略、同值重挂载和压缩后的移除。Go 与 TypeScript 在课程用例里每次换进程交替运行，固定发行包自重启。 [目标提示实验](labs/sdk-parity.md#57-目标提示怎样跨重启更新)

模型线上的默认目录需要按工具名排序。进一步对照 Flash 的 `defer_loading` 时，发现交接后两端重新声明了所有活动工具。TypeScript 的 `get_goal` 多写的空 `required` 被视为 schema 变化。对齐原版的省略形状后，重新挂载的目标工具保留历史激活，最后一个 Flash 请求中 `tool_addition` 的顺序和替换提示的位置均通过三方契约。

Magpie `kimi/k3.1-pro` 通过固定 SDK 客户端和回环转发收到三方的真实请求。初次都回答门槛 2，重启调整后都回答 4，六次 HTTP 200。回环代理同时核对了输入报文确实新增替换说明与门槛 4。

`npm run lesson -- 62` 双端专项通过 2 项，固定发行包专项通过 1 项。Go 竞态构建通过该契约，固定 SDK 客户端回归通过。按 `npm ci` 重装后的第 62 阶段全量门禁通过 289 项。

下一处目标差异在固定发行包上复现。用图片附件执行 `/goal edit`，三方都记录一条图片在前的普通用户消息并发出一次模型请求。原版命令回执后等待该输入的模型应答，再把正文作为查询完成结果。Go 和 TypeScript 在模型响应前就发出完成通知，正文仍是命令回执。三方均拒绝带图的 `/goal pause`。 [原版活动观察](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L96)

## 第 63 阶段

旧两端对带图的 `/goal edit` 先发命令完成文本，而固定发行包等附件输入产生的模型回合。用回环请求门禁复现旧实现的提前通知。双端将附件消息 ID 与命令 ID 一起交给查询观察器，命令回执仍可先发。模型成功则回填正文，HTTP 400 则报告 `error`。两种结果下都能读到已持久化的新目标，带图的 `/goal pause` 被拒绝。 [目标附件实验](labs/sdk-parity.md#58-目标附件怎样影响查询结算)

默认提示下的首次 Magpie 探针只在 Go 收到符合验收的纯文本答复。改用同一条合成收图确认提示，固定 SDK 客户端经三方各把一张合成 PNG 内联送进 `kimi/k3.1-pro`。回环代理在 Files 请求上返回 404，真实 Messages 各收到一次 HTTP 200。模型返回 `IMAGE_RECEIVED`，原查询的完成通知回填同一正文。

`npm run lesson -- 63` 双端专项通过 2 项，固定发行包专项通过 1 项。按 `npm ci` 重装后依次通过第 62、63 阶段门禁及全量 `npm run verify`，共 291 项，包含全部 100 小课检查。Go 竞态构建通过两项新契约，Linux 与 Windows amd64 交叉构建通过。

下一块原版对照是计划模式。固定发行包在空闲会话收到 `/计划` 或 `/plan off` 时写入 `plan/mode`，此时不发模型请求。下一次普通提示才携带模式指令，`exit_plan_mode` 已经开放时会保留在目录中。独立跑真实 SDK 宿主评审，批准后在同一回合的下一步记录 `false` 并继续请求模型，关闭评审则保留计划模式并结束回合。两次均未写沙箱或审批策略事件。固定源码的计划模式与 SDK 评审五组测试通过 92 项。 [原版模式选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L463) · [原版评审](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L330)

## 第 64 阶段

固定发行包先通过契约，旧 Go 和 TS 都缺少计划模式插件入口。实现把当前模式和是否曾经启用从 `plan/mode` 折叠出来，并让已接纳的步骤同时决定系统提示和当步工具目录。空闲开关不产生模型请求，忙时开关等到下一步。带图片的命令把文本与图片送进同一回合的下一步，附着查询按输入 ID 等待模型结果。Go 和 TypeScript 双向交接已启用的会话。 [计划模式实验](labs/sdk-parity.md#59-计划模式何时进入下一步)

## 第 65 阶段

评审复用了宿主的双向提问通道。批准在原工具批次完成后为下一步提交静默退出，反馈按工具错误回填。关闭由工具指示运行时在持久化批次后结束回合。双端旧成功记录校验拒收最后是工具结果的回合，调整为核对工具调用 ID 与结果的顺序，只接受 SDK 产生的完整批次。用另一端恢复关闭后的会话，再向模型发送普通提示。 [计划评审实验](labs/sdk-parity.md#60-计划评审怎样决定回合走向)

固定 SDK 客户端通过 Magpie `kimi/k3.1-pro` 驱动原版、Go 和 TypeScript。真实模型分别提交计划，宿主收到 Markdown 和评审意图后批准，真实模型再返回 `PLAN_REVIEWED`。三方各两次 HTTP 200，查询均以 `completed` 结算。反馈和关闭使用确定性的回环回复验证。

## 第 66 阶段

在宿主关闭计划评审前提交第二条 `/plan`。固定发行包继续第 2 回合第 2 步并结算两条命令。旧 Go 与 TS 都只发两份请求，第二个查询没有完成通知。修复后，运行时在提交工具批次并观察结束标记时复用已有的下一步认领判断。原版与双端都把关闭评审结果及新的用户输入带入第三份请求。 [评审期间输入实验](labs/sdk-parity.md#61-关闭评审后怎样处理已排队的输入)

真实 SDK 客户端经 Magpie `kimi/k3.1-pro` 对三方分别实测。省去种子请求后，模型在同一回合两次交互，保留活动模式，并为两条查询返回 `STEER_HANDLED`。共收到 6 次 HTTP 200。

## 第 67 阶段

三方逐项验证模式、工具参数及宿主通道。首次对照中，固定发行包和 TypeScript 接受用 U+00A0 分隔的标题，Go 返回 `INVALID_ARGS`。Go 复用 SDK 的 Unicode 空白判断。共用验收还检查五种错误码、工具正文、请求总数和宿主调用次数。 [评审错误实验](labs/sdk-parity.md#62-评审请求在哪一层被拒绝)

真实模型测试中，原版和 TypeScript 第一次获得预期的 Unicode 标题，Go 第一次收到的评审正文与目标文本不同。Go 复跑比对实际模型参数和宿主正文，确认完全一致且包含 U+00A0。三方的关闭查询均以空正文结算，合计 4 次 HTTP 200。

按 `npm ci` 重装后，第 64–67 阶段的两端专项门禁各通过 2 项，固定发行包通过同一组 4 项，Go 竞态构建通过 4 项。固定 SDK 客户端回归覆盖两端与 Go → TypeScript → Go 会话恢复，Linux 与 Windows amd64 交叉构建通过。最终 `npm run verify` 通过全部 299 项，含 100 小课的编号和链接检查。

下一处差异已复现两次。向空闲会话先发计划正文 A，马上发普通提示 B。待首个模型请求挂起，再发计划正文 C。固定发行包首个计划输入排入 `next-step`，实际入模顺序为 A、C、B。Go 入模顺序相同，首个计划输入仍排在 `next-turn`。TypeScript 先接纳普通提示，入模顺序为 B、C、A。后续需校正空闲计划唤醒及两类输入的准入时序。 [原版唤醒](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L181) · [原版认领](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L201)

## 第 68 阶段

两端将空闲计划输入放入 `next-step`，由该输入唤醒会话。首步认领同批已有输入，保留后来到达的普通提示的下一回合位置。TypeScript 先完成计划命令的准入和回执，再接随后发来的普通提示。共用探针验证两端与原版按 A、C、B 入模，两条计划查询等到会话空闲，都返回 B 的正文。 [计划输入实验](labs/sdk-parity.md#63-空闲计划怎样唤醒并认领输入)

已验证普通恢复和强杀恢复。原版的 JSONL 写入可以晚于回执，强杀前从临时日志确认 C 的入队已经落盘。恢复时 C 仍保留自己的 ID，等新普通提示唤醒后，在同一个步骤中排在新提示前。课程会话在 Go 与 TypeScript 之间双向接续。固定 SDK 客户端经 Magpie `kimi/k3.1-pro` 分别驱动三方，三次答复皆按 A、C、B，两条计划查询最终均返回 B，合计 9 次 HTTP 200。

## 第 69 阶段

等普通提示 B 回执后再发计划 A，旧双端会将 A 提到 B 前，并在首份请求里开放计划工具。固定原版先认领 B 并捕获工具视图，模式随后落盘，首步只随 B 追加切换说明。A 与稍后发出的计划 C 一起进同一回合的第二步。这一步才发送活动指令与 `exit_plan_mode`。

两端把待认领输入及模式视图保持到首步提交，忙时切换的说明作为该步骤直接贡献的消息记录。恢复校验把这条说明和打开步骤前的 `plan/mode` 关联，兼容旧日志里的排队说明。专项验证覆盖原版调用、双端 HTTP 投影和双向恢复。 [首步认领实验](labs/sdk-parity.md#64-普通提示回执后的计划怎样影响首步)

固定 SDK 客户端通过 Magpie 的 `kimi/k3.1-pro` 复跑。三方各两次 HTTP 200。首份请求带 B 和切换说明，第二份请求再带 A、C、规则和退出工具。模型答复为 B、C，两条计划查询均返回 C。

重装依赖后，第 68、69 阶段的双端专项通过 4 项与 2 项，原版共通过相应的 3 项。Go 竞态构建复跑第 64–69 阶段共通过 7 项，Linux 与 Windows amd64 交叉构建及固定 SDK 客户端回归通过。最终 `npm run verify` 共通过 305 项，包含全部 100 小课检查。

后续要对照不等待提示回执的情形。冷、热会话本地探针都显示，先发送普通提示 B 后立即发送计划 A，原版的异步传输和准入允许 A 先被认领。用一次标准输入写入把两条 JSON-RPC 行发送到最新二进制，固定发行包实际依次处理 A、C、B，双端仍先处理 B，再把 A、C 一起送进同一回合的第二步。后续门禁要保留已经收到 B 回执的第 69 阶段行为。 [原版 drainLines](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L188) · [原版 prompt](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L362)

## 第 70 阶段

用一次标准输入写入复现普通提示 B 与后发计划 A 的分派差异。旧双端先把 B 送进模型，固定发行包先接纳 A。Go 区分读到首批帧、启动提示准备与提交入队，图片准备不占用标准输入读循环。TypeScript 按读取批次启动请求，共用同一会话打开操作，在会话内串行提交已准备的输入。保留第 69 阶段中已接纳普通提示的首步视图。 [同批请求分派实验](labs/sdk-parity.md#65-同批-sdk-请求怎样完成准入)

原版和两端分别通过冷会话、热会话普通查询回退和带图普通提示。合成文本经 Magpie 的 `kimi/k3.1-pro` 实测，三方按 A、C、B 答复，两条计划查询均返回 B，共 9 次 HTTP 200。

## 第 71 阶段

原版先写带图命令的 `command/run`，在准备图片时仍能接纳普通输入。旧双端等图片准备完成才写命令开始。新实现同样先分配命令 ID 并记录提交，再在锁外准备图片，然后在锁内运行处理函数。同批文本命令保持其独立的即时准入路径。坏图在修改模式前以同一命令 ID 结算，验证了无效图片和 `/plan off` 同时存在时的错误顺序。 [命令附件准入实验](labs/sdk-parity.md#66-带图命令何时开始和结算)

Magpie 实测三方第一份请求都没有图片，第二份请求都含内联合成图。真实模型先答 B，再答 A，计划查询结算为 A，合计 6 次 HTTP 200。图片准备失败使用控时回环测试。

## 第 72 阶段

先发计划，再在同一次标准输入写入中发送 `shutdown`。旧 Go 同步处理首条请求并提交模式，固定原版和 TypeScript 在会话准入前已收到关闭。Go 将同批会话请求的实际准入延到批次处理，先响应关闭。原版和双端都核对冷、热会话的取消结果及零模型请求。另先等待计划命令成功回执再关闭，跨语言恢复确认已经提交的模式仍在。 [关闭准入实验](labs/sdk-parity.md#67-同批关闭怎样影响未准入命令)

第 69–72 阶段在固定发行包定向通过 4 项。Go 竞态构建定向通过 15 项，Linux 与 Windows amd64 交叉构建通过。固定 SDK 客户端复验跨语言会话接续和工作目录、图片、原生命令。`npm run lesson -- 72` 通过 2 项，随后 `npm run verify` 通过 311 项。

## 第 73 阶段

将 `initialize` 与六条有效会话请求放在一次标准输入写入。旧双端提前发布路由，首条查询成功并写入计划模式。固定发行包的初始化先等待模型配置解析，已经进入处理的会话请求以 `SDK server is not initialized` 失败。两端在读到当前批次的请求后再发布初始化结果，统一未就绪错误。初始化失败没有发布路由，成功回执后同一会话可正常送模。 [初始化准入实验](labs/sdk-parity.md#68-初始化何时开放会话请求)

通过 Magpie `kimi/k3.1-pro` 复跑。原版、Go 和 TypeScript 在同批拒绝 `/plan`，未写命令或模式。三方各自只让后续提示入模，各获一次 HTTP 200 和完整的 `READY` 答复。

另将 `initialize` 与 `shutdown` 放在同一次冷启动写入。固定发行包和两端都返回初始化信息和关闭回执，期间没有模型请求。

另用原始 stdio 探测重复初始化。源码将它标为不受支持，固定发行包仍接受这次调用，已打开和新打开的会话分别向回环服务发送 `deepseek-v4-pro` 和 `deepseek-flash`。双端仍返回 `already_initialized`，两个会话都保留第一条路由。后续可在对照其他生命周期边界时复跑这一观察。 [初始化路由发布](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L286) · [会话模型配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L708)

## 第 74 阶段

固定发行包在路由就绪检查前验证等待和工作目录参数。旧双端优先返回未初始化，初始化后又使用课程自定义的未知会话错误。两端移动类型校验并返回原版消息，等待直接查询当前进程的会话表。用同一 store 重启后，先等已落盘会话得到未知会话，恢复后等到空闲。在整个实验中只有创建会话后的正常提示触发一个模型请求。 [等待与目录校验实验](labs/sdk-parity.md#69-等待怎样查找当前进程的会话)

`npm run lesson -- 73` 和 `npm run lesson -- 74` 各通过 2 项。第 69–74 阶段在固定发行包定向通过 6 项，课程定向回归通过 29 项，Go 竞态构建定向通过 16 项。Linux 与 Windows amd64 交叉构建通过。固定 SDK 客户端再次验证 Go → TypeScript → Go 接续、目录、图片和压缩。按固定源码复跑 RPC 帧对照，原版与课程 RPC 各自保留现有的非法 JSON 和空 ID 行为。

`npm run verify` 首轮通过 314 项，Go Bash 启动退出用例有一次被判为启动超时。该用例在当前构建单独连跑 30 次通过，第 47 阶段双端专项通过 10 项。完整门禁重跑通过 315 项，包含全部 100 小课和本地链接检查。

## 第 75 阶段

子进程设置 `TZ=America/Toronto` 时，原版为省略 `timeZone` 的普通提示记录 `America/Toronto`，旧双端均省略该字段。TypeScript 补上进程采样。Go 使用固定 Node 生成的名称映射，显式提交 `Europe/Kyiv` 时能和原版一致记录 `Europe/Kiev`。时区表用 ICU 78.3 和 tz 2026e 规范化名称，并从操作系统的 `2026f-rearguard` 数据补齐候选。重新生成比对字节一致。数字或无效名称在送模前得到原版错误。 [时区记录与恢复实验](labs/sdk-parity.md#70-提示何时采样并保留时区)

已排队提示在强杀后保留 ID 和原先采样的 `Asia/Shanghai`。以 `TZ=America/Toronto` 换进程恢复时，只有新提示用新值。原版自恢复，课程双向跨语言恢复。Magpie `kimi/k3.1-pro` 各收到一个合法提示，三方均记录 `Asia/Shanghai`，各返回一次 HTTP 200 和完整回复。

另清除子进程 `TZ`，原版和双端在本机 macOS 都读取宿主时区，并与宿主 `Intl` 一致。Linux 和 Windows amd64 通过交叉构建，Windows 通过 `go vet`，两平台的宿主发现仍待运行验证。

补测非 IANA 的 `TZ` 写法。在 macOS 上，`UTC+00:00` 让固定原版回落到宿主时区，Go 当前省略字段。`PST8PDT` 在本机 Node 22.23.2 与固定 Node 24.22.3 的采样结果不同。把课程 TypeScript 改用固定 Node 后，四个探针与原版一致，第 75–76 阶段三项 TypeScript 契约也通过。

## 第 76 阶段

原版 `handleRequest` 在 SDK 就绪前验证查询字段、时区类型和路由块的结构。旧双端先返回未初始化，初始化后也用课程通用错误。两端现在先验证查询结构，再按会话和实际路由处理时区和输入。Go 延后采用普通提示专有的附件错误，TypeScript 先从原始块确认命令，再解析普通提示的存储引用。用空对象图片引用和扩展块验证命令附件错误；普通提示的扩展块准入及原版附件存储结构属于后续对照。 [查询校验实验](labs/sdk-parity.md#71-查询在哪一层检查内容)

`npm run lesson -- 75` 通过 4 项，第 76 阶段通过 2 项。固定发行包第 68–76 阶段定向通过 11 项。实际夹具对比未初始化和已初始化两侧，合法普通查询只提交一次模型请求，裸命令独立结算。

通过 Magpie `kimi/k3.1-pro` 复跑时，每种运行时的三条格式错误均在 HTTP 之前结束，合法普通查询共获 3 次 HTTP 200。Go 竞态构建专项通过 16 项。固定 SDK 客户端验证目录、图片、压缩及 Go → TypeScript → Go 接续。

重装依赖后，`npm run verify` 通过 321 项，包含全部 100 小课的编号、练习和本地链接检查。固定 commit 的 RPC 帧对照也通过。

## 第 77 阶段

原版 `session/prompt` 在打开会话后读取内容数组。空数组、单个空格和带附加字段的文本都得到回执。旧双端在会话打开前拒绝上述输入。两端将普通提示的解码移到打开会话以后，允许这些数组，并在会话日志保留 SDK 内容。缺失数组、`null`、对象及空块元素仍返回原版错误，`session/wait` 可观察已经打开的空闲会话。 [普通提示实验](labs/sdk-parity.md#72-普通提示怎样保存原始内容)

模型投影继续复用文本及图片层，保留空格文本，省略空字符串、用户来源的推理与工具调用块。`document` 先接纳入队，随后由 DeepSeek Messages 报 `UNSUPPORTED_CONTENT`，没有发送 Messages HTTP。重启对照原版自恢复和课程双向跨语言恢复。空提示与附加字段历史继续送模，`document` 历史在恢复后仍于投影阶段失败。

Magpie `kimi/k3.1-pro` 复跑时，三方均在 SDK 事件保留文本附加字段，向模型只发送可投影文本，各取得一次 HTTP 200。扩展块已经收到输入回执，随后结算为 `UNSUPPORTED_CONTENT`，无模型请求。第 09、16、26、52、68–77 阶段单独通过 41 项。

`npm run lesson -- 77` 通过 2 项，固定发行包第 70–77 阶段通过 9 项，Go 竞态构建定向通过 17 项，固定 Node 的 TypeScript 第 77 阶段也通过。Linux 与 Windows amd64 通过 Go 交叉构建。固定 SDK 客户端通过目录、附件、压缩和 Go → TypeScript → Go 接续，固定源码 RPC 帧对照通过。

重装依赖后，`npm run verify` 通过 323 项，包含全部 100 小课和链接检查。

## 第 78 阶段

旧双端在解码整批前检查计数和普通提示的额外图片字段。原版先解码所有编码图，再检查数量、总字节、声明媒体和单图。双端采用同一顺序，保留 `session/query` 提前验证路由块的规则。首张图声明不支持的媒体、末张图 Base64 无效时，普通提示先报 Base64。21 张末张坏 Base64 同样先报解码错误，21 张编码都正确时才报告数量超限。 [编码图批次实验](labs/sdk-parity.md#73-编码图批次按什么顺序校验)

三方验证拒绝批次不产生附件文件、用户事件或模型请求。成功样本保留规范化图像引用并去掉编码图附加字段。已存引用与 20 个编码图可一起提交，重复字节落为同一对象。

## 第 79 阶段

双端接受 `attachment-local` 的三个编码图限额。用单图 `size`、总字节 `2 × size - 1` 和数量 2 复现恰等、超一个字节、总量及计数错误。原版和双端在同一个 `/plan` 命令结果报告总字节超限，模型不接收该计划。第二份只含总量的补丁整体替换前一份，其他值回到默认，空补丁恢复整组默认。 [图片限额实验](labs/sdk-parity.md#74-图片限额怎样通过配置生效)

`npm run lesson -- 78`、`npm run lesson -- 79` 各通过 2 项，固定原版第 71、76–79 阶段通过 5 项。通过 Magpie `kimi/k3.1-pro` 向三方复跑，超总量的批次不发请求，合法样本各内联一张 PNG 并以 HTTP 200 完成，三次回复均为 `IMAGE_OK`，且没有工具调用。

首次 Magpie 样本已收到 HTTP 200 并发送内联图片，单字母响应断言未通过。复跑采用明确的 `IMAGE_OK` 夹具，同时对照响应结束、回合完成及零工具调用。固定发行包第 70–79 阶段共通过 11 项。Go 竞态构建定向通过 9 项，Linux 与 Windows amd64 通过交叉构建。固定 SDK 客户端通过 Go → TypeScript → Go 恢复，固定源码 RPC 帧对照通过。

重装依赖后 `npm run verify` 通过 327 项，包含 100 小课验收。课程 TypeScript 改用固定原版 Node 后，第 78 与 79 阶段各通过 1 项。

## 第 80 阶段

复现后将文件读取从两端的 SDK 准入移到 Messages 视觉准备。修复前定向契约在两端复现 `attachment_missing` 或 `attachment_corrupt` 的早期回绝。三方现在都会给合法引用回执。文本路由发带短哈希的占位文字，视觉路由发出五次本地重试后以 `TRANSPORT` 和 `DeepSeek Messages transport failed` 结算。课程的磁盘读取仍校验内容和符号链接。 [持久图片读取实验](labs/sdk-parity.md#75-持久图片何时读取)

两端互相恢复视觉失败的会话，在新文本请求中观察原用户引用的占位。如果用固定发行包运行这份契约，原版从自己的存储恢复。Magpie `kimi/k3.1-pro` 的文本路由共三次 HTTP 200，三方保留持久引用，网关请求携带占位并以 `REFERENCE_OK` 正常结束，没有 Files 请求和工具调用。

`npm run lesson -- 80` 通过 2 项，固定发行包第 70–80 阶段通过 12 项。

## 第 81 阶段

把单图和单消息限额的较小值传给工具内的文件读取。两端修复前都将 91 字节的合成 PNG 当成成功结果，即使配置已将上限收紧至 70 字节。修复后交换单图和单消息的配置值，三方都只保存 70 字节的图片，并将另一条工具结果作为 `FS_TOO_LARGE` 回填。 [工具图片限额实验](labs/sdk-parity.md#76-read_image-何时拒绝超限文件)

在真实网关路径中由回环响应指定两次读取，把工具结果发给 Magpie `kimi/k3.1-pro`。原版、Go 和 TypeScript 各发送一张图片与一条纯文本工具错误，各收到 HTTP 200、`IMAGE_LIMIT_OK` 和流结束，三个回合完成。

`npm run lesson -- 81` 通过 2 项，固定发行包第 70–81 阶段通过 13 项。第 19 阶段的 `read_image` 工具与第 81 阶段合跑通过 8 项。

Go 竞态构建定向通过 8 项，并完成 Linux 与 Windows amd64 交叉构建。TypeScript 使用固定发行包的 Node 24.22.3 复跑第 80 与 81 阶段各 1 项。复验固定源码 RPC 帧对照和固定 SDK 客户端的 Go → TypeScript → Go 会话恢复。

重装依赖后 `npm run verify` 通过 331 项，覆盖 100 小课及两种语言的新旧 SDK 契约。

## 第 82 阶段

两端修复前遇到五项源图和保存配置会在启动时退出。修复后 SDK 普通提示、计划命令和 `read_image` 共享源图像素与单边限制。同批合法图后附超限图时，整个批次在写入前失败。保存独立应用总像素、单边缩放以及字节目标。目标设成 1 字节时，最小编码保留 6 × 4 的尺寸。透明图缩放后保存为 WebP。两端互相恢复在较宽配置下保存的 9000 × 2 图像并按当前模型请求预算投影。 [图片尺寸实验](labs/sdk-parity.md#77-源图准入和保存尺寸如何配置)

`npm run lesson -- 82` 通过 4 项，合跑第 16、19、29、32 和 82 阶段通过 25 项。Magpie `kimi/k3.1-pro` 用 7 × 4、6 × 4 两张合成图复验。前者在三个进程均被拦下，后者各内联一张 3 × 2 透明 WebP，共 3 次 HTTP 200，均得到 `IMAGE_GEOMETRY_OK`。

固定发行包第 70–82 阶段通过 15 项。TypeScript 用固定发行包的 Node 24.22.3 跑第 29、32、82 阶段共 8 项。Go 的同组竞态构建首次在第 29 阶段的 10 秒门禁超时，关闭竞态进程的退出等待后，保留竞态检测重跑共通过 7 项。Linux 与 Windows amd64 交叉构建通过。

重装依赖后 `npm run verify` 通过 335 项，包含 100 小课验收。固定源码的 RPC 帧对照和固定 SDK 客户端的 Go → TypeScript → Go 会话恢复复验通过。

额外测量两张 6 × 4 合成图缩放后的对象。原版与 TypeScript 的 JPEG 为 295 字节、透明 WebP 为 134 字节，两种输出的完整哈希分别相同。Go 的对应输出为 634 和 122 字节。三个进程都保留预期的媒体类型和 3 × 2 尺寸。

在 macOS x64 另用 `CGO_ENABLED=0` 的独立 Go 探针直接调用本地的 libvips 8.18.7，复现两份逐字节相同的编码。该实验只有这两张图及该平台的证据，Go CLI 当前仍走课程编码器。

## 第 83 阶段

固定发行包按启动目录解析相对 `attachment-local.config.dshHome`。修复前两端在加载该配置时退出。修复后普通上传、原生命令、`read_image`、视觉投影和估价使用同一附件存储。源对象写到 `attachments/v1/objects`，请求预览写到 `cache/attachments/request-images`。相对工具输入从 SDK 会话目录解析，`llm-deepseek/files-v3.json` 落在环境指定的 Harness home。 [附件目录实验](labs/sdk-parity.md#78-附件源图和预览放在哪里)

先用相对路径建立会话，再换语言以绝对路径恢复。缓存预览的修改时间、文件字节和 Files 索引相同，无新上传。固定发行包与课程双端另用各自的新会话互读附件引用，原版产生的预览和租约能被课程端直接复用，原版也能读取课程双端发布的源图和租约。

`npm run lesson -- 83` 通过 2 项。通过 Magpie `kimi/k3.1-pro` 的三方恢复路径验证了自定义目录中的 48 × 32 预览。实际请求各得到 HTTP 200 和 `IMAGE_HOME_OK`。

固定发行包第 70–83 阶段通过 16 项。Go 竞态构建和固定 Node 24.22.3 下的课程 TypeScript 分别跑第 17、83 阶段通过 5 项。Linux 与 Windows amd64 交叉构建通过。另用两端发起 `/compact`，实际摘要请求都含自定义根的源对象提示与内联图，两个命令都成功结算。

首轮全量门禁通过 336 项。第 47 阶段有一项把 PTY 退出判为启动超时，单例复跑通过。本阶段附件用例在首轮均通过。完整重跑 `npm run verify` 通过 337 项，包含 100 小课验收。固定 SDK 客户端的 Go → TypeScript → Go 会话恢复复验通过。

Go 的逐字节编码实验新增固定签名的本地调用路径。用 `CGO_ENABLED=0` 和 libvips 的 GObject 属性接口直接调用固定发行包实体库。从 Go 内存传入 PNG 字节，复跑第 82 阶段的 JPEG、透明 WebP，两份都逐字节相同。结果仍限于 macOS 上的独立探针；课程 Go CLI 的编码器仍待接入。

## 第 84 阶段

同时给出 `DSH_HOME` 和 `DSH_STORE` 时，原版把源图和预览写入 `DSH_HOME`。修复前两端只写旧的会话目录，新契约在读取目标文件时报 `ENOENT`。修复后两端在默认根落盘，同一会话恢复时仍能原位读取旧目录源图，并继续使用旧预览的字节和修改时间。显式空字符串 `dshHome: ""` 的三方都解析为进程启动目录。课程的 `DSH_STORE` 单独作为环境覆盖时保留旧布局。 [默认附件目录实验](labs/sdk-parity.md#79-默认附件目录如何兼容旧会话)

主目录有同长度坏对象时，两端以 `TRANSPORT` 结算，回环服务没有收到 Files 或 Messages 请求。移除夹具坏对象后，将同字节图重新上传，新源对象落入默认根，旧目录文件与预览仍可读。

`npm run lesson -- 84` 通过 2 项，固定发行包第 70–84 阶段通过 17 项。Magpie `kimi/k3.1-pro` 三项实测覆盖原版自恢复与两种跨语言恢复。每次都实际接收两张 48 × 32 预览，返回 HTTP 200、`DEFAULT_HOME_OK` 和流结束事件。

Go 竞态构建与固定 Node 24.22.3 下的课程 TypeScript 各通过第 83、84 阶段两项。Linux 与 Windows amd64 交叉构建通过。固定 SDK 客户端的 Go → TypeScript → Go 会话恢复复验通过。

重装依赖后 `npm run verify` 通过 339 项，包含 100 小课验收。

编码差异的后续语料扩大到 PNG、透明 PNG、JPEG、带 EXIF 方向的 JPEG、WebP、透明 WebP、GIF 和 16 位 PNG。第 84 阶段用固定发行包与两端实际 CLI 落盘比对，TypeScript 八份都与原版同字节，Go 八份都不同。独立 Go 探针对同一组及另外八张奇数尺寸图运行固定 libvips。按原版安排 JPEG 缩小解码、WebP 比例解码、16 位转换和透明通道处理时，两组探针共 16 份输出与参考编码同字节。这些结果只覆盖 macOS x64 和本次语料。 [原版颜色与缩放准备](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/normalization.ts#L73)

重复使用顺序解码栅格会在第二次编码时报 `out of order read`。独立 Go 实验先把缩放结果转为内存栅格，再复跑质量序列。JPEG 在第 2 个候选质量 75 达标，透明 WebP 的三个候选均超目标，选中质量 60 的最小结果。两者与参考结果逐字节相同。

## 第 85 阶段

将 libvips 8.18.7 接入 Go CLI 的归一化和请求预览。通过固定签名的 GObject 属性传入原始字节、解码缩放和质量参数。对八种素材及字节上限为 1 的两个附加场景，比较持久引用、磁盘对象和实际 Messages 预览。旧 Go 在第一个对象哈希处失败。接入后，固定发行包、Go 和 TypeScript 每端各通过十组对象与十组预览的逐字节检查。缓存有效时继续使用已有文件和租约，缺少匹配库的独立分发仍可使用课程编码器。 [逐步实验](labs/sdk-parity.md#80-怎样对齐图片编码字节)

`npm run lesson -- 85` 通过两项，固定发行包第 70–85 阶段通过 18 项。`npm run verify` 通过 341 项，覆盖 100 小课的结构及链接。Go 竞态构建通过第 83、85 阶段，固定 SDK 客户端完成 Go → TypeScript → Go 的会话恢复。Magpie `kimi/k3.1-pro` 实测三端各发送两张字节相同的预览，得到 HTTP 200、`CODEC_PARITY_OK` 和正常回合结束。

macOS x64 上用 `CGO_ENABLED=0` 构建独立 Go 二进制，把锁定的动态库放在同一目录，复跑第 85 阶段通过。只复制 Go 二进制时，第 82 阶段的保存与恢复用例走课程编码器并通过。Linux amd64、Windows amd64 和 darwin arm64 通过无 CGo 交叉构建。固定 Node 24.22.3 下的课程 TypeScript 通过第 85 阶段。

在一个 Go 进程内同批提交 16 个会话，每种素材并发提交两次，全部完成。各回合都使用三档均超出目标的配置，实际落盘的最小候选与参考文件逐字节相同。

第 85 阶段的附加语料复用了三端实际 CLI。PNG EXIF、动画 GIF、8 位灰度 PNG、16 位灰度 PNG、灰度 JPEG 和这次的 16 位 P3 PNG 的落盘字节吻合。固定原版和 TypeScript 接纳动画 WebP，并拒绝含损坏首帧、损坏第二帧及截断数据的三种输入。当时 Go 在解码准入处将它们全部判为 `invalid_image`。带或不带 ICC 的 CMYK JPEG、带 Display P3 ICC 的 WebP 和 8 位 PNG 可入队，Go 当时输出的颜色转换字节不同。独立原生探针直接读取动画首帧，在缩放前应用嵌入 ICC 或默认 CMYK 配置。六份样本均得到逐字节参考结果。

## 第 86 阶段

在 Go CLI 中用 libvips 检查动画 WebP 容器和完整首帧。先按头部画布尺寸检查准入，再按解码结果检查声明媒体类型。损坏首帧、损坏第二帧和截断容器在发布附件前失败。有效动画经 SDK 上传和 `read_image` 得到同一首帧对象及同一预览。缩放前应用 ICC、16 位 RGB 的 P3 中间色域和无配置时的默认 CMYK 转换。用五张图逐一核对磁盘对象、SHA-256 和实际 Messages 内联字节。 [逐步实验](labs/sdk-parity.md#81-动画首帧和内嵌色彩如何保存)

`npm run lesson -- 86` 通过 Go 和 TypeScript 的四项。固定发行包单独通过两项。Magpie `kimi/k3.1-pro` 实测三端各发送两张字节相同的预览，均收到 HTTP 200、`RED GREEN` 和正常的回合终态。课程与原版的坏图提示文案有差异。Go 动画准入使用匹配版本的 libvips。

按锁定依赖重装后，`npm run verify` 通过 345 项，包含 100 小课的顺序与本地链接校验。

固定发行包第 70–86 阶段通过 20 项。Go 竞态构建通过第 82、85、86 阶段的五项。固定 Node 24.22.3 执行课程 TypeScript 的第 85、86 阶段通过三项。固定 SDK 客户端完成 Go → TypeScript → Go 的会话恢复。Linux amd64、Windows amd64 和 darwin arm64 通过无 CGo 交叉构建。固定 Linux 和 Windows amd64 原生库的四个新增 ABI 符号均可查到。

在 macOS x64 用无 CGo 二进制复测。只复制二进制时，课程静态编码回退通过第 82 阶段两项。把固定的动态库放在二进制旁边后，第 86 阶段 Go 的两项通过。另用默认归一化上限比较无需缩放的图。原版保留单帧动画容器和只带 `pHYs`、`gAMA` 或 `sRGB` 块的 PNG，两种课程实现仍会重编码这些输入。两帧 WebP 与带描述注释的 PNG 在三端均会重编码。

另用隔离目录验证了会话交接的待实现边界。原版 `sdk-minimal` 写物理 v4 的纯文本 `session.v4.jsonl`，首条为 `type: session` 的 header。课程写 `.sdk/<id>/events.jsonl`，首批以 `{event}` 包装。原版重开自己的会话、Go 写入后由 TypeScript 恢复，都在后续实际 HTTP 请求里带回原提示。换到另一种存储布局后，原版拒绝恢复课程会话，Go 和 TypeScript 均拒绝恢复原版会话。三条拒绝路径都没有发模型请求。 [原版 sdk-minimal 存储配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L172) · [原版物理格式](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/format.ts#L256)

将两轮课程纯文本会话的事件拆成原版物理行后，原版先在第 0 条记录拒绝从 1 开始的序号。探针按原版从 0 开始写入后，原版成功恢复并在实际 HTTP 请求携带原提示，随后在该文件追加了 11 条事件。这是临时目录的转换实验，日常启动仍使用各自的存储。

逆向探针重用原版首轮的 `cwd`，把原版首步与用户消息装进课程的事务记录。两端会拒绝原版消息 ID。隔离探针在副本中把 ID 转为课程格式，并略去课程尚未折叠的 `session/title`，之后 Go 与 TypeScript 都恢复成功，实际请求带回原提示。正式互读仍需保留原始 ID、标题及事件引用。

macOS 上独立进程对原版会话旁的 `session.lock` 持有 `flock` 时，原版拒绝写恢复，释放后正常续轮。反过来，原版恢复后持有的锁会阻止独立进程获取同一 inode 的写锁。 [原版写入排他](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/lease.ts#L70)

## 第 87 阶段

在 Go 与 TypeScript 中原位恢复显式 `DSH_HOME` 下的无压缩 V4 根会话。既有 `session.v4.jsonl` 成为这份会话的持久化来源，关闭写句柄后可交给另一个运行时。读回时保留原版 ID 和标题，把零起始事件转换给恢复投影；写回及 SDK 通知使用原版坐标。恢复期间检查同一写入锁，原版会回绝活跃的课程写者。在下一次追加前修剪未完成尾行，完整坏行和不支持的更高代际均拒绝。课程的新会话及原有 journal 继续使用原布局。 [逐步实验](labs/sdk-parity.md#82-原版会话文件怎样跨进程交接)

固定原版、Go、TypeScript、原版依次从同一会话发起四次 Magpie `kimi/k3.1-pro` 调用。HTTP 请求中的所有前置提示完整且只出现一次，四次均为 HTTP 200。第一轮确认保存合成代号，三个恢复回合均返回该代号。每次都在原文件之后追加事件，序号连续。

挂起模型请求后强杀，实测原版 → Go、Go → TypeScript、TypeScript → 原版均在同一 V4 文件追加中断收尾及新回合。原版在正常关闭后检查最终持久行。每条旧输入在续轮 HTTP 请求中只出现一次。手动压缩曾出现回执序号为 48、实际摘要序号为 47，以及课程对端无法折叠原版的逐行摘要。接入原版回执坐标及摘要的逻辑分组后，两端再次恢复会话并向模型发送摘要检查点。

补测在挂起的回合后提交第二条输入，等它的原消息 ID 进入原版日志再强杀。原版自恢复和三个交接方向均在恢复及等待期间保持静默。提交新输入后先执行已排队输入，按原回执 ID 只记录一次，然后执行新输入。

反向补测用固定发行包装配 `commands` 和 `command-compact`，实际写出两份原版摘要。Go 和 TypeScript 分别恢复并在实际 Messages 请求中发送检查点。原版这两份摘要用普通数组记录来源序号。

`npm run lesson -- 87` 通过两项，固定发行包第 70–87 阶段通过 21 项。Go 竞态构建通过第 87 阶段及第 10 阶段强杀恢复四项，固定 Node 24.22.3 下 TypeScript 的第 87 阶段通过。固定 SDK 客户端跑通课程旧日志的 Go → TypeScript → Go，也用公开的 `resumeSession` 和 `run` 完成原版 → Go → TypeScript → 原版的 V4 交接。Linux amd64、Windows amd64 和 darwin arm64 无 CGo 交叉构建通过。

依赖重装后的第一次全量在第 47 阶段的 Bash 启动退出用例报超时。该用例独立复测通过，随后 `npm run verify` 全量复跑通过 347 项，覆盖 100 小课的编号和链接。

新建会话的补测只设置 `DSH_HOME`。三端均可在原进程查询目录，也能在第二个同语言进程恢复已完成的会话。只有固定原版在首个提示后创建 V4 文件，课程仍写 `lesson-sdk`。固定原版允许通过 `sessions.config.root` 定制存储根，并把 Unicode 与标点组成的会话 ID 转成路径段，header 保留原始 ID。课程的新建原版布局与这一配置入口仍待对齐。 [原版延迟写入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L203) · [原版路径编码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/format.ts#L201)

固定原版中，两个进程先为同一目录下的同 ID 执行 `working-directory/get`，仍无磁盘会话。第一进程提交提示并占有写锁后，第二进程的 `prompt` 返回回执，`wait` 正常返回，但生命周期发出 `turn/end:error`，没有发模型请求。唯一的 V4 文件只包含第一进程的提示，释放后可恢复。

## 第 88 阶段

两端新增纯文本 V4 根会话的延迟创建，支持隔离 `DSH_HOME` 和 `sessions.config.root`。以 UTF-16 编码单元转义磁盘路径，保持原始 header ID。首批持久事件和 header 通过暂存文件发布，原版写锁持有到句柄关闭，禁止覆盖既有文件。以前存在于 `lesson-sdk` 的课程会话仍可恢复。未配置 V4 存储且没有显式 home 的课程入口沿用原有临时行为。 [逐步实验](labs/sdk-parity.md#83-新会话何时发布原版日志)

真实三端 CLI 对照包含首次写入竞争和两种关闭时序。落败进程先收到提示回执与失败终态，未调用模型。关停时仍持锁返回锁错误，已释放则返回文件存在。固定原版和双语言互相接手同一文件，逐字节保留已经提交的前缀。两端同时补齐普通和压缩调用的 Messages 会话请求头。固定原版、Go、TypeScript 的中文加 emoji 用例均保留日志，六次尝试在发送前失败。 [契约](../tests/contract.mjs)

Magpie `kimi/k3.1-pro` 在两个新建目录完成 Go → 原版、TypeScript → 原版的真实交接。四次 HTTP 200。每份请求中的合成原提示仅一次，原版两次续轮都返回保存的代号。验证使用隔离目录和合成数据。

固定发行包第 70–88 阶段通过 23 项。Go 竞态构建和 Node 24 上的 TypeScript 都通过第 87–88 阶段。另用 CR/LF 包裹 Latin-1 ID 复跑三端，确认 header 和磁盘保留原值，实际请求只携带归一化后的值。Linux amd64、Windows amd64 和 darwin arm64 的 Go 交叉构建通过。

加入压缩前的 `npm run verify` 通过 351 项。首尾 CR/LF 归一化的补测覆盖固定原版、Go 和 TypeScript，随后纳入第 89 阶段全量门禁。

## 第 89 阶段

Go 与 TypeScript 在独立 `sessions.config.root` 中支持 `compression: zstd`。首帧仅含 header，后续独立帧保存事件批次。读取压缩文件时，先逐帧核验结构和完整帧的校验和，再把 JSONL 交给同一 V4 投影。Go 使用 Go 编码器，TypeScript 使用 Node 的 Zstandard API。启动后的首次存储访问检查根目录编码，防止配置错根时再写出另一格式。 [逐步实验](labs/sdk-parity.md#84-怎样从压缩日志恢复完整事件)

夹具在最后一个 raw block 中放入完整标题和一段未结束的 JSON，之后截掉块尾。上一完整帧的最后偏移用作截断点。Go 补入通用解码器未交付的 raw 前缀，TypeScript 通过 zlib flush 读取。两端补写完整记录，保留早先压缩帧的原始字节。坏校验和与完整帧中的半条 JSON 都拒绝恢复，磁盘保持原样。固定原版在 `session/resume` 中追加 `session/end-seed` 并已修复，课程在随后的持久写入做修复。 [契约](../tests/contract.mjs)

固定发行包覆盖原版自恢复，以及 Go、TypeScript 各自与原版双向交接，共五条。课程定向覆盖 Go → TypeScript 和 TypeScript → Go。在隔离构建中经 Magpie `kimi/k3.1-pro` 复做两端新建、原版续写，共四次 HTTP 200。两次原版回复读出了首次保存的合成代号。

`npm run lesson -- 89` 通过 2 项，固定发行包第 70–89 阶段通过 28 项。独立 Go 竞态构建、Node 24.22.3 的 TypeScript 定向测试和三个 Go 交叉编译通过。官方 SDK 客户端用公开的 `resumeSession` 和 `run` 完成 Go → TypeScript → 原版，三次收据、三次模型请求、同一文件和历史正文各出现一次均验收。

首次全量有 352 项通过，TypeScript 第 38 阶段超时。该用例顺序启动 35 个 CLI。交替测空日志和分类夹具，旧 CLI 的中位启动耗时分别为 329、336 毫秒；把 SDK 服务及配置模块延迟到 `sdk-minimal` 入口后，分别为 132、133 毫秒，命令输出逐项一致。第 38 阶段按原有 10 秒限额回归通过。 [TypeScript CLI](../ts/cli.ts)

修复后重新执行 `npm run lesson -- 89` 和 `npm run verify`。定向 2 项与全量 353 项通过。全量中的 TypeScript 第 38 阶段耗时 4.6 秒。 [第 89 阶段验收](labs/sdk-parity.md#84-怎样从压缩日志恢复完整事件)

迁移基线已覆盖纯文本和压缩 V3。前一轮缺少结束事件、没有开放 step，而且入队事件紧接着连续编号的下一轮时，固定原版为前一轮补入中断终态。写入独立的 V4 文件后，标题引用跟随原消息新序号，旧文件原样保留。若旧 step 仍打开，原版拒绝恢复并保留 V3，不发布 V4。第 89 阶段的课程构建拒绝这两种 V3 输入。 [原版中断补写](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/migration.ts#L65)

## 第 90 阶段

V4 恢复先使用原尾事件的时间补齐中断回合，再持久化 `session/end-seed`，不通知宿主，也不联系模型。再次恢复时若标记仍是末条记录，原文件不增长。对撕裂压缩档，补写动作随恢复中的首次持久写入完成。 [原版中断回合修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/index.ts#L804) · [逐步实验](labs/sdk-parity.md#85-恢复时怎样保存待生效的模型)

两端各自重放待生效的 `model/selection`，以最后使用的 `request/header` 作为后备。当前初始化时仅更换路由或显式推理档位便可保存并通知选择。重复恢复后，待生效选择的显式档位可沿同路由进入 Messages 请求。测试比较了落盘序号、宿主通知、零模型调用和重启后的请求。引入实现前 Go 与 TypeScript 均在缺少恢复标记处失败，`npm run lesson -- 90` 通过两端的交接用例。 [Go 请求投影](../go/cmd/dsh/sdk_request_header.go) · [TypeScript 请求投影](../ts/sdk-request-header.ts)

Magpie `kimi/k3.1-pro` 验证 Go → 原版 → TypeScript 的压缩会话与 TypeScript → Go → 原版的纯文本会话。两次只恢复并关闭推理的操作均保存选择且零模型请求。两次省略档位的续轮实际禁用推理并答对首轮留下的合成代号，前后四次真实请求均得到 HTTP 200。


首次全量校验有 354 项通过，TypeScript 第 50 阶段漏掉了两次轮询之间到达的 PTY 提示符。隔离构建把轮询间隔调长后稳定复现。Go 与 TypeScript 现在在提交新命令时清除提示符证据，空轮询会重新计时和分段采集，同时保留已经看到的同一命令提示符。保持原有轮询间隔后，第 50 和 51 阶段共 18 项定向用例通过。原版在这一层另有内核前台进程的输入等待状态。 [原版等待判定](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L579)

## 第 91 阶段

Go 与 TypeScript 在原版日志的会话写锁内准备 V3 根会话的 V4 后继。现有投影检查回合和消息后，重新核对源文件字节以及保留的子会话 header，再用排他发布创建同编码的 V4 文件。发布前遇到开放 step 或错误工具调用 ID 时，V4 路径从未出现。回环夹具覆盖纯文本和压缩档、标题序号 7 到 8 的变化、源文件逐字节保留，以及工具包装里的结果、调用 ID、错误标志和两处扩展。 [逐步实验](labs/sdk-parity.md#86-旧-v3-会话怎样发布为-v4)

固定发行包第 91 阶段的四项契约通过，覆盖原版发布基线、Go 和 TypeScript 分别发布并续写后由原版复读，以及旧工具包装转为独立 tool 角色。固定原版在第一条历史消息为 user 的夹具上会追加迟到的系统消息，再次恢复时由自己的校验拒绝。课程双端在相同历史上保留现有消息面。 [原版首条系统消息约束](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/relationships.ts#L124)

Magpie 验证选用 `kimi/k3.1-pro`。Go 迁移压缩档、TypeScript 迁移纯文本档，两次迁移均为零模型请求。固定原版作为迁移后的首个写入者发出两次 Messages 请求，均得到 HTTP 200，并分别读回旧历史中的合成代号。V0–V2、继承历史、子会话目录与更多 V3 正文类型尚待对齐。

第 91 阶段快照的 `npm run verify` 通过 359 项。固定原版与双端复跑第 87–91 阶段共通过 17 项。

## 第 92 阶段

按固定 V3 词表区分已知事件和旧插件自定义事件。在两个语言实现中，不透明正文和引用都放在持久层，运行时只用通用序号继续重放。在夹具中插入一个合成的中断终态后，普通标题引用从 8 改到 9，两个扩展事件只更改事件序号和名称，原坐标列表保持 4、6、7。原版把区间引用展开，课程双端输出同一列表。未知必需事件、标注可忽略但正文损坏的已知标题事件都拒绝发布。 [原版事件词表与前缀](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/extension-identities.ts#L8) · [逐步实验](labs/sdk-parity.md#87-旧扩展事件怎样保留自己的含义)

迁移前 Go 与 TypeScript 均在旧扩展夹具上返回 `session_corrupt`。修复后，固定原版参与的三个方向通过，回环续轮均携带一次正常旧提示，未发扩展正文。另用 Magpie 的 `kimi/k3.1-pro` 复做 Go 压缩迁移和 TypeScript 纯文本迁移，均由原版续写。两次迁移零模型请求，之后两次 HTTP 200，模型均读回已知历史代号，消息体不含扩展探针。历史紧凑行、嵌入正文的扩展块及更早代际仍待验证。

第 69 阶段补测先等待首个 HTTP 请求后再发计划切换。固定原版和两端在第二步写入切换说明。先前的夹具只等待普通提示回执，处理顺序可发生在第一步落盘前或后。验收按 `plan/mode` 与 `step/start` 的实际序号判定说明属于哪份请求，同时对照两份请求的工具集和普通提示顺序。

## 第 93 阶段

Go 与 TypeScript 在消息的正文数组转换历史自定义块，保留嵌套数据和工具参数 schema。共享门禁核对入队副本和已接纳消息都将 V3 的 `tool-addition` 改为 `plugin:tool-addition`，并保留 `__proto__`。与固定原版一样，恢复成功，后续实际请求在本地因无法表示该内容返回 `UNSUPPORTED_CONTENT`，回环服务无新请求。

`deferLoading` 的准入取决于字段是否位于工具定义层。门禁用 `false` 复做 V4 专用字段出现在 V3 工具定义的实际失败，检查旧文件不变和 V4 从未发布。工具的嵌套 `parameters.deferLoading` 被逐项对比并保留。 [原版正文转换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/content.ts#L21) · [逐步实验](labs/sdk-parity.md#88-旧消息块何时能进入模型请求)

第 93 阶段快照的 `npm run verify` 通过全部 365 项。固定原版参与第 69、87–93 阶段共 23 项通过，Go race 测试及 Linux／Windows amd64 交叉编译通过。在相同主工作区构建复跑 Magpie 的两条第 92 阶段交接，两次续轮均收到 HTTP 200。

## 第 94 阶段

旧文本系统消息缺少片段列表时，两端记下待重建状态。恢复不接触模型，第一次续轮用当前配置替换原有系统首条记录并写入重置位。固定原版参与的三个方向及课程双向恢复通过。Go 压缩档和 TypeScript 纯文本档经 Magpie `kimi/k3.1-pro` 分别收到 HTTP 200。真实请求包含当前系统提示，旧系统提示保留在磁盘，固定原版在续轮后可再次恢复。 [旧系统提示实验](labs/sdk-parity.md#89-旧系统提示怎样在续轮前重建)

## 第 95 阶段

原版和课程双端对照 V2 请求头的系统文本切换。首步后的空系统节点和请求头前的旧提示替换分别以源事件时间及确定性 ID 生成。标题引用跟随原先用户消息移动，空工具列表和空默认项被清掉。越过开放步骤边界的旧系统调整拒绝发布。 [原版 V2 阶段](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v2-to-v3/src/migration.ts#L45) · [V2 请求头迁移实验](labs/sdk-parity.md#90-v2-请求头怎样迁移成系统消息)

发现并修正独立的 V4 坐标问题。`developer/message` 的 `headerSeq` 归事件数据顶层，两端在物理记录与内部投影之间转换该字段。新产物指向真实的前一条请求头，固定原版可读回。旧课程自引用在紧邻请求头的情况下由两端在内存归一，源字节保留。完整 V2、继承、V0–V1 和历史压缩物理行仍待对齐。 [原版工具声明](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L673)

第 94、95 阶段分别以 `npm run lesson -- 94` 与 `npm run lesson -- 95` 通过两端门禁。固定原版参与两阶段的 6 项测试通过。Go race 测试和 Linux／Windows amd64 构建通过。Node 24 运行两阶段共 4 项定向契约通过。

V2 真实用例中，Go 迁移 Zstandard 档，TypeScript 迁移纯文本档。两个进程各向 Magpie `kimi/k3.1-pro` 发送一次续轮请求，均收到 HTTP 200，读回普通旧用户文本，使用当前系统提示。固定原版随后以同一文件再次恢复，额外模型请求为零。

第 95 阶段合入后的 `npm run verify` 通过 369 项。固定原版参与第 69、87–95 阶段共 29 项通过。主工作区复跑 Go、TypeScript 迁移 V2 的两条 Magpie 续轮，均为 HTTP 200，原版复读均为零模型请求。

## 第 96 阶段

V1 连续完成的文本分片通过相邻版本迁移。物理 `text-chunks` 与普通 `assistant/chunk` 合并后保留两个时间差，终态引用必须完整。旧文件逐字节保留，助手消息、结束事件与标题引用在新文件中使用连续的坐标。固定原版与双端按同一夹具交接，Magpie 的两次真实续轮均在请求中携带一次历史助手正文，读回其中的合成代号。 [原版成功流归并](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v1-to-v2/src/migration.ts#L258) · [逐步实验](labs/sdk-parity.md#91-v1-助手分片怎样并入消息)

## 第 97 阶段

V0 独立文件将 `turn/start.trigger`、请求头里的旧数组前缀及平铺消息先转换为 V1 输入。两端按旧会话 ID 和源序号生成消息标识，对没有旧 Inbox 收据的规范化用户消息保留历史投影。V0 fallback 请求头拒绝发布 V4。固定发行包自迁移，以及 Go 和 TypeScript 各自发布后由原版复读，均使用同一合成夹具。两条 Magpie 续轮的 Go 和 TS 解释路径都在模型请求中保留了一份旧助手正文。 [原版消息归一化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v0-to-v1/src/migration.ts#L343) · [逐步实验](labs/sdk-parity.md#92-v0-平铺消息怎样恢复身份)

## 第 98 阶段

三个运行时对照带父会话 ID 的 V3 历史。转换先补中断终态，再把标题引用和 inherited 标记放到迁移后的序号。普通恢复标记与带 `inherited: true` 的边界在事件数据上可区分。缺少继承标记时 V4 不发布。原版黑盒测试通过 3 项，课程第 95–98 阶段通过 8 项。Go 压缩档和 TypeScript 纯文本档各经过一次 Magpie `kimi/k3.1-pro` 请求，均获 HTTP 200，普通旧用户历史只出现一次，原版随后可接手。 [逐步实验](labs/sdk-parity.md#93-带继承历史的-v3-边界怎样移动)

第 98 阶段合入后的 `npm run verify` 通过 375 项。固定原版参与第 69、87–98 阶段共 38 项通过。Go race 测试及 Linux／Windows amd64 交叉编译通过，Node 24 的第 96–98 阶段定向 6 项通过。

## 第 99 阶段

历史 V3 父会话的目录由保留的直接子文件补齐。读取选中的子文件，按最后一个继承标记之后的唯一可解释描述确定模式。证据不足时保留子 ID 和创建时间，标为 `unknown`。发布前对照相关物理文件和摘要。课程两端用相同夹具复做了已知描述、空文件回退、同时间排序、无关父会话排除及冲突拒绝。 [原版证据收集](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/catalog-migration.ts#L27) · [逐步实验](labs/sdk-parity.md#94-旧父会话怎样补齐子会话目录)

V3、V4 子会话都在 SDK 直接恢复前返回与原版同样的诊断。回环用例检查模型请求为零、子会话文件未发布新版本、已发布原文件逐字节保留。此阶段对齐历史读取与目录，创建并管理子代理还需要单独的运行时能力。 [原版 SDK 准入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L708)

固定原版参与第 69、87–99 阶段的 40 项全部通过。第 99 阶段双端新增 4 项契约全部通过。Go 压缩档和 TypeScript 纯文本档各向 Magpie `kimi/k3.1-pro` 发出一次续轮请求，两次均收 HTTP 200，原日志和子会话日志逐字节保留。固定原版分别复读两个新版本，额外模型请求为零。Go race 测试及 Linux／Windows amd64 构建通过。

收尾的 `npm run verify` 通过 377/379 项。第 48 阶段的 Go Bash 孤儿进程回收用例和第 49 阶段的 Go Bash 零等待就绪用例都因 PTY 启动超时失败。用 `node --test --test-name-pattern '^chapter (48 Go persistent-bash-dispose-orphan|49 Go persistent-bash-readiness-zero) ' tests/contract.mjs` 连续单独复跑两次，每次均通过 2/2 项。全量中的超时原因仍待确认。

## 100 课的练习入口与回归范围

原来只想读一课也会构建两端，基础测试和 SDK 共用近万行源码，旧练习树还需要复制新用例。现在按需要选择入口。

| 目的 | 命令 | 检查什么 |
| --- | --- | --- |
| 读一课 | `npm run lesson -- 071 --read` | 从教材原文读取本课，止于排查提示 |
| 对照自己的程序 | `npm run lesson -- 071 --practice ../dsh-practice-provider` | 在练习目录构建两端，使用 main 的分帧用例 |
| 验收基础课程 | `npm run check:course` | 一次构建，28 项基础契约与 4 项教材检查 |
| 交付运行时改动 | `npm run verify` | Go 检查、双端构建、课程和 SDK 全量契约 |

脚本模型移到 [Go](../go/harness/scripted.go) 与 [TypeScript](../ts/scripted.ts) 的独立文件。TS 仍从 runtime 导出 scripted。基础契约在 [课程用例](../tests/course-contract.mjs)，[完整入口](../tests/contract.mjs) 导入同一批用例。CLI 进程与回环模型只在 [共用夹具](../tests/cli-fixture.mjs) 里装配。新增六项覆盖 CLI 参数与转义、轮次配置、数量边界、授权顺序、损坏日志及 RPC ID。

逐一执行 100 个只读入口，通过 8 个无效参数检查。对照 [课程目录](lessons/README.md#从哪一个失败开始) 的 9 组历史版本，验证起点失败及完成版本通过。用 GitHub Markdown 接口渲染十个单元，用 github-slugger 计算标题锚点，100 个索引目标全部匹配。README 的脚本模型、受限工具、跨语言回放、失败尝试与 RPC 示例均以本地进程核验。

### 回归中发现的环境依赖

- 第 57 阶段的工作区写入策略允许临时目录。仓库位于 `/tmp` 时，测试的外部目标也落在允许范围。将夹具放进用户主目录下独立的临时子目录，结束时清理。在原临时副本和主工作区分别复测，两端都按预期拒绝外部写入。
- 第 48 阶段的孤儿进程夹具在 Node 启动后 800 毫秒退出。额外延迟启动 1.1 秒时，两端均先碰到原有 1.6 秒时限。只将主动退出场景的测试启动时限调整为 4 秒后，带延迟的两端都报告 `STARTUP_EXITED`，子进程收到信号并完成清理。第 48 阶段全部 8 项通过。
- 第 34 阶段要验证两个客户端等待同一个 Files 索引锁。两端启动速度不同时，先上传的一端可能提前耗尽锁等待时间。夹具现在先完成两端初始化，在收到两个上传请求后一起响应。保留 3 秒到达检查、运行时 2 秒锁等待和双写断言，定向复测通过。

### 本轮验收记录

拆分基础测试后的首轮 `npm run verify` 通过 379/379。加入新检查后，在独立副本执行 `npm ci` 和 `npm run verify`，386 项中 363 项通过、7 项失败、16 项超时。按用例全名复测这 23 项，前两次共 19 项在项目时限内通过。第 48 阶段 TypeScript 孤儿进程测试曾触发 5 秒工具超时，随后以相同配置通过。

第 38 阶段的上下文分类、第 28 阶段双向裁剪恢复和第 10 阶段 TypeScript 会话修复仍有超时。仅在临时副本将测试外层时限改为 60 秒，四项断言都通过，依次耗时 11.44、9.43、8.87 和 11.23 秒。仓库保留 10 秒时限。

回到主工作区按原时限复测，第 28 阶段 TypeScript 裁剪后由 Go 恢复通过。累计 23 项中有 20 项按正常配置复测通过。第 38 阶段 TypeScript、第 28 阶段 Go 裁剪后由 TypeScript 恢复、第 10 阶段 TypeScript 仍超时。基础课程 `npm run check:course` 通过 32/32，全量回归尚未一次通过。

### 2026-12-12 · 第 10、28、38 阶段超时复盘

以这次优化前的版本为对照。第 38 阶段 TypeScript 一次实测耗时 7.51 秒，其中 35 次同步 CLI 调用占 7.41 秒。单次平均超过约 286 毫秒，光是这些调用就会用完整项的 10 秒。第 28 阶段三种压力条件依次启动 7 个 SDK 进程，第 10 阶段三个崩溃位置串行启动 9 个 SDK 和 3 次回放。独立场景的进程启动与退出时间累加，放大了机器负载造成的波动。

- 第 38 阶段按事件前缀生成独立日志，同时最多运行 4 个真实 CLI。保留全部 35 次检查，并比对读取前后的日志原文。
- 第 28、10 阶段各自并行运行 3 个独立场景。组内仍按顺序写入、关闭、重启、恢复。CLI 读取和回放支持取消。每个父测试仍限 10 秒，单次 CLI 仍限 5 秒。运行时代码未改。
- 临时对照实验使用同一套可执行文件，在 TypeScript CLI 入口用 Node 预加载脚本延迟启动，普通命令延迟 350 毫秒，SDK 延迟 1550 毫秒。旧版三项均超时。修改后第 38、28、10 阶段对应父测试分别用时 5.19、5.85、9.25 秒。延迟只用于对照实验，仓库的常规命令不注入延迟。

常规验证执行 `npm run check:course`（32/32）、`node --test tests/course.mjs`（4/4，已计入基础检查）及 `node --test --test-name-pattern '^chapter (10|28|38) ' tests/contract.mjs`（12 项父测试与 82 项子测试均通过）。原先超时的第 38、28、10 阶段测试分别耗时 2.04、2.84、4.10 秒。本轮验证范围为基础课程及这三个完整阶段。
