# 用 Go 从零搭建 Agent，逐步读懂 DeepSeek Harness

这是一门给 Go 开发者的**非官方实作课**。你会从一个函数开始，写出能查价、记住上下文、申请写入权限并修复 Go 函数的 Agent。每一步都用测试观察状态变化，再去 [DeepSeek Harness（DSH）固定版本](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079) 找做同一件事的函数。

一件商品 7 元，买三件。第一次请求模型时，只有后台知道单价。模型要求查价，Go 程序检查权限、调用工具，把结果交回模型。**如果用户只允许查目录状态，第二次请求里还应该有价格吗？**

**第一遍只做前 5 章。** 能解释第 4 条消息为什么会从总价变成拒绝，再继续到第 17 章，亲手验收一次代码修复。第一次用 Go 或刚开始编程，可以先[跟一笔订单读懂 Go](book/start.md)。

[第 01 章](book/01-ask.md) · [按问题选章节](book/README.md#按问题选章节) · [原版源码导读](book/reading.md) · [功能差距与开发顺序](docs/go-gaps.md) · [实测证据](docs/parity.md)

## 第一次动手

在 macOS 准备 [Go 1.26.12 或更新版本](https://go.dev/dl/)，建议安装受支持版本的最新补丁。用 GitHub 的 **Code** 菜单复制地址并克隆，或下载 ZIP 解压。用终端进入包含 `go` 和 `book` 的仓库根目录。前七章只用 Go 标准库、脚本模型和本机回环服务，无需 Node.js 或模型密钥。

```sh
cd go
go version
go run ./cmd/learn 01
go test -v ./_work -run '^Test01'
```

**第一题要先看到失败。** 如果提示“空输入应在调用前被拒绝，调用次数 1”，说明一条本应拦住的请求已经发出。打开 `_work/01_ask.go`，让 `Ask` 在调用前检查输入和取消状态。只重跑最后一行。确保空白和已取消的请求调用零次，正常输入原样调用一次。

卡住时先看[第 01 章的提示](book/01-ask.md)，再看[计数测试](go/learn/01_ask_test.go)和[参考实现](go/learn/01_ask.go)。通过后在同一目录运行 `go run ./cmd/learn 02`。如果你已经做过第 01 章，生成器会保留作答。想从别的章节试起，先看[单独练习](book/README.md#第一次动手)。

## 选一条学习路线

| 你现在想做什么 | 从哪里开始 | 看到什么就可以继续 |
| --- | --- | --- |
| 跟着 Go 写一个 Agent | [450 章主线](book/README.md)。先做 01–05、06–17，后面按问题选读 | 能在自己的 `go/_work` 里复现失败、修复并解释一条新输入 |
| 查某一步为什么这样设计 | [100 个双语言小实验](docs/lessons/README.md)。在根目录试 `npm run lesson -- 034 --read` | 说清工具从哪一步消失，再到 [Go 第 05 章](book/05-policy.md)验证 |
| 看 SDK、编辑器或真实项目如何接入 | [SDK 实验](docs/labs/sdk-parity.md)或[编辑器握手](docs/labs/acp.md) | 能区分请求已受理、模型开始工作、修改真正写入磁盘 |

三套编号独立。`go run ./cmd/learn 04` 在 `go` 目录生成第 04 章练习。`npm run lesson -- 034` 在根目录检查小课。`npm run lesson -- 04` 检查整个第 04 阶段。用 ZIP 可以学 Go 主线，按历史版本重做小实验需要[包含教学标签的克隆](docs/lessons/README.md#选一种练习方式)。

## 从一笔订单到修改代码

| 顺序 | 要解决的故障 | 怎么知道自己做对了 |
| --- | --- | --- |
| [01–05 工具循环](book/01-ask.md) | 模型要求执行两个工具，其中一个没有权限 | [第 04 章](book/04-loop.md)画出 5 条消息。[第 05 章](book/05-policy.md)让拒绝结果带回原调用 ID，计算函数执行 0 次。 |
| [06–08 接上 HTTP](book/06-http.md) | 一个汉字和两组参数被拆进不同的数据块 | 重组参数，在[第二次请求](book/08-trace.md)里找到配对的两条结果。 |
| [09–12 保存和并发](book/09-store.md) | 两人争写同一版本，三个工具又乱序完成 | 只有一份提交成功。工具按完成顺序腾出名额，按请求顺序回填。 |
| [13–16 审批与进程通信](book/13-gate.md) | 只批了一次编辑，却收到了第二次写入请求 | 查实际写入次数，分清[收到请求和完成任务](book/16-sdk.md)。 |
| [17 修复 Go 函数](book/17-repair.md) | `Total(3)` 把乘法写成加法，得到 10 | 先复现失败。模型改完后，宿主独立测试 1、3、100 三组输入。 |

**先在第 05 章停一次。** 做完前五章后在 `go` 目录运行下面两行，盯着第 4 条消息看。

```sh
go run ./_work/cmd/shop 3
go run ./_work/cmd/shop -status-only 3
```

第一次是 `total:21`，第二次是 `tool_denied`。原版在同一组受限输入下返回 `Error: unknown tool "catalog_total"`。两边都没有算价，模型能推断的信息却不同。到 [Test05Replay](book/05-policy.md#5同一个-call-2原版给模型看什么) 找出是哪道检查拦住了它。

完成第 17 章后，可以做[双商品报价](book/cart.md)检验能否独立设计，或让[子任务分工](book/19-spawn.md)、[修改真实文件](book/26-page.md)、[在编辑器里批准一次写入](docs/labs/acp.md)。后续章节可按问题选读。

## 课程与项目现状

- 项目以 macOS 为验收平台。Go 与 TypeScript 各自实现运行时。原版对照固定在 `0.2.3-alpha.3`，各项行为的已测范围和差异见[对齐账本](docs/parity.md)。
- 研究实现时，从[一笔订单的五个检查点](docs/labs/launcher.md#一笔订单的五个检查点)进入，或直接查[各主题的复跑命令](#按主题查复跑命令)。
- Go 版可运行 `headless`、`sdk-minimal`、`acp`、`sdk`。本机阅读器用来学习源码，原版的完整 Web 和桌面应用仍待实现。
- [下一阶段](docs/go-gaps.md#开发顺序)要让 Go 版 Agent 修好本仓库的第 13 章练习。第一步先弄清楚，[批准它写报价后，再用 Bash 写收据还需要问一次吗？](docs/go-gaps.md#下一次从这里开始)

## 边读边检查程序在做什么

在 `go` 目录运行 `go run ./cmd/book`，浏览器打开 [本机阅读器](http://127.0.0.1:7331)。在右侧选“多工具报价”，把数量从 3 调成 4，先猜哪条事件应该从 21 变成 28。点到那一步，点击 `Go L…` 直接高亮负责这一步的代码，再点“对照 Go 与原版”，把同一职责的两段代码并排读一遍。按 Ctrl+C 关停服务。

![本地阅读器，左侧章节、中间教材、右侧逐步查看本机 Go 的执行事件](book/assets/reader.png)

网页运行固定的 Go 示例，不会执行你的练习代码。用 `go test ./_work` 检查自己的进度，`go test ./learn` 检查全套参考实现。

**想深入 Go 运行时**，从 [进阶实作](book/README.md#给-go-开发者的进阶实作) 进入。你会直接重写被 CLI 和 SDK 调用的代码，保留原文件，通过 `go test -overlay` 让测试编译你的版本。想检查自己写的测试够不够用，可以试[三组反向练习](book/prove.md)。运行 `go run ./cmd/learn -prove 04`，让你的测试抓住三个结果看起来正常的错误实现。

想先看终点，在 `go` 目录执行 `go run ./cmd/repair`。原函数把乘法写成加法，`Total(3)` 算出 10。宿主先复现失败，只给模型读和局部编辑的能力，最后独立运行 1、3、100 三组测试。第 17 章完成后改用 `go run ./_work/cmd/repair`，这次由你写的代码负责验收。

## 源码怎么读

```mermaid
flowchart LR
    A[CLI / stdio RPC] --> B[App]
    B --> C[Agent loop]
    B <--> D[Session journal]
    B --> I[Durable attempt log]
    B --> J[RPC progress]
    C --> E[Model provider]
    C --> F[Tool registry]
    F --> G[Catalog tools]
    E --> H[Scripted / DeepSeek SSE]
```

先在课程代码中把请求从入站追到最终文本，再找上游同一职责。上游利用 Cordis 装配模型、工具、会话和 agent loop，课程用显式注入展示这几处依赖。起步单元的工具是固定目录查询和总价计算。课程的 JSON-RPC 方法集和 journal 格式以本仓库契约为准。 [DeepSeek Harness 固定版架构](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/docs/architecture.md)

| 职责 | Go | TypeScript |
| --- | --- | --- |
| 脚本模型 | [scripted.go](go/harness/scripted.go) | [scripted.ts](ts/scripted.ts) |
| Agent loop | [runtime.go](go/harness/runtime.go) | [runtime.ts](ts/runtime.ts) |
| 工具注册及权限 | [tools.go](go/harness/tools.go) | [tools.ts](ts/tools.ts) |
| App 与会话日志 | [app.go](go/harness/app.go) · [store.go](go/harness/store.go) | [app.ts](ts/app.ts) · [store.ts](ts/store.ts) |
| 启动子任务并交付结果 | [delegate.go](go/harness/delegate.go) | [delegate.ts](ts/delegate.ts) |
| 进程内读写和编辑 | [workbench.go](go/harness/workbench.go) | [workbench.ts](ts/workbench.ts) |
| 分支种子和尾部修补 | [fork.go](go/harness/fork.go) | [fork.ts](ts/fork.ts) |
| 创建 V4 分支 | [离线命令](go/cmd/dsh/sdk_native_fork.go) · [活会话](go/cmd/dsh/sdk_controller_fork.go) | [sdk-native-fork.ts](ts/sdk-native-fork.ts) |
| 尝试日志及状态查询 | [attempts.go](go/harness/attempts.go) | [attempts.ts](ts/attempts.ts) |
| HTTP 和 SSE adapter | [deepseek.go](go/harness/deepseek.go) | [deepseek.ts](ts/deepseek.ts) |
| CLI 与 RPC | [main.go](go/cmd/dsh/main.go) · [rpc.go](go/cmd/dsh/rpc.go) | [cli.ts](ts/cli.ts) · [rpc.ts](ts/rpc.ts) |
| SDK 与原版会话迁移 | [sdk.go](go/cmd/dsh/sdk.go) · [sdk_native_migrate.go](go/cmd/dsh/sdk_native_migrate.go) | [sdk.ts](ts/sdk.ts) · [sdk-native-migrate.ts](ts/sdk-native-migrate.ts) |

## 继续研究原版与双语言实现

[100 个小实验](docs/lessons/README.md) 按问题细分，适合补一处薄弱环节。[SDK 实验](docs/labs/sdk-parity.md) 继续到协议、权限、真实进程和原生存储。[课程设计调研](docs/teaching-research.md) 记录了四个成熟项目的做法。Go 和 TypeScript 两套运行时独立执行，共用行为测试。每次谈到对齐，都以 [固定版本的原版源码](docs/sources.md) 和 [验证证据](docs/parity.md) 为准。

### 本地运行

以下命令从**仓库根目录**运行。双语言实验需要 Node.js 22.19+ 和 npm，推荐已验证的 Node.js 22.23.2。首次安装会下载依赖，部分包会执行安装脚本。先确认源码可信，再在独立练习目录运行。

默认示例使用固定输入。文件、终端和插件实验会产生真实读写或启动子进程。只在可丢弃的工作区练习，避免传入账号和业务数据。接入外部模型可能上传内容并产生费用。详见[安全说明](SECURITY.md)。

```sh
npm ci
npm run build
./dist/dsh-go run 'report 3'
node dist/ts/cli.js run 'report 3'
```

两端各输出一行 JSON。先看 `text`，再沿 `events` 追踪八个事件。目录状态由第一个工具返回，第二个工具用单价 7 乘以数量 3。

```text
report 3
  1     turn.started
  2     model.request     round 1
  3–4   catalog_status    call-1 → catalog:ok
  5–6   catalog_total     call-2 → total:21
  7     model.request     round 2
  8     turn.completed    catalog:ok | total:21
```

只改一个条件，预测第二个工具会返回什么。

```sh
DSH_PROFILE=status-only ./dist/dsh-go run 'report 3'
```

结果变成 `catalog:ok | tool_denied`。第 6 个事件记录拒绝原因，第二轮模型仍能生成回答。沿 [第 034 课](docs/lessons/04-composition.md#034-让-profile-成为运行期能力集合) 检查权限，再看 [原版怎样装配工具](docs/original-dsh.md#04-schema-可见性怎样跟上当前能力)。

### 按问题找小实验

| 你想弄清的问题 | 动手入口 | 最后能核对什么 |
| --- | --- | --- |
| 如何从一条输入走到第二次模型请求？ | [001–010 CLI](docs/lessons/01-first-turn.md) · [011–020 消息](docs/lessons/02-messages.md) | 一次 turn 里的两次 round |
| 如何让模型安全地使用工具？ | [021–030 执行](docs/lessons/03-tools.md) · [031–040 权限](docs/lessons/04-composition.md) | 调用 ID、参数校验、可见和可执行的工具 |
| 进程退出后，哪些数据还可靠？ | [041–050 会话](docs/lessons/05-session.md) · [051–060 并发](docs/lessons/06-journal.md) | 跨语言续聊、半写文件与写入冲突 |
| HTTP 的碎片怎样变成工具调用？ | [061–070 请求](docs/lessons/07-provider.md) · [071–080 SSE](docs/lessons/08-sse.md) | 跨块汉字、交错参数、流结束原因 |
| 怎样把程序接到另一个宿主？ | [081–090 RPC](docs/lessons/09-rpc.md) · [091–100 插件](docs/lessons/10-capstone.md) | 通知、错误恢复、扩展与交付 |

三位数字选小课，两位数字选实现阶段。先试下面两条，查看课程只需 Node，运行检查会构建两端。

```sh
npm run lesson -- 071 --read
npm run lesson -- 071
```

如果想亲手补上缺失的代码，从 [练习起点](docs/lessons/README.md#选一种练习方式) 创建工作树。完成基础课程后，沿 [失败与中断](docs/labs/attempts.md) 进入 [进阶实验](docs/lessons/README.md#进阶实验)。例如 `071` 练习 UTF-8 分片，`71` 检查 SDK 命令附件的准入顺序。

## 从一条命令继续实验

在同一个 Bash 或 Zsh 终端定义下面两个函数，后续例子可互换语言。

```sh
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node ./dist/ts/cli.js "$@"; }
```

<details>
<summary>展开配置、插件、工具切换、跨进程恢复和 RPC 的命令</summary>

### 不启动模型，先搞清哪份配置生效

先做[一次调价实验](docs/labs/launcher.md)。只用 Go，在 `go` 目录运行 `go test -v ./internal/launcher -run '^TestShop'`，观察同一组文件按不同顺序读取时得到的 9、12、9 元。然后练习 [重建命令分界](book/390-argprefix.md)、[恢复旧目录](book/394-swapback.md)、[记录真实改写者](book/398-changeset.md) 和 [解释退出码](book/405-schemaexit.md)。

在仓库根目录构建后，沿用上面两个函数。下列命令创建隔离配置，生成的文件只在临时目录内。导出也会初始化内置配置和重建 `cordis.yml`，不要指向个人 DSH 目录。

```sh
(
  set -eu
  lab=$(mktemp -d)
  export DSH_HOME="$lab/home"
  go_dsh sdk-minimal --dump-default-config > "$lab/default.yml"
  go_dsh --profile sdk-minimal --dump-config > "$lab/active.yml"
  cmp "$lab/default.yml" "$lab/active.yml"
  ts_dsh sdk-minimal --dump-config-schema > "$lab/schema.json"
  node -e 'const doc=require(process.argv[1])["x-cordis"]; console.log(doc.profile, doc.entries.length, doc.complete)' "$lab/schema.json"
)
```

预期输出 `sdk-minimal 37 true`。可以检查 `sdk-minimal`、`headless`、`acp`、`sdk`、`web` 五套内置配置。后四套的 Schema 在固定原版也有不完整项，会输出可解析文档并退出 1。可实际启动单次任务、最小 SDK、[编辑器 ACP](docs/labs/acp.md) 与 [SDK 应用](docs/labs/sdk-app.md)。Web 和桌面应用仍有缺口。**`--from-default-profile` 会替换整个自定义配置目录**，不会保留原先的插件与补丁。

### 插件装好了，为什么看不见

先做[插件管理实验](docs/labs/plugin-command.md)。在 `go` 目录执行 `go test -count=1 -v ./internal/plugin -run '^TestDeep41[4-7]'`，只用 Go 就能观察同名包遮挡、禁用选择、平台拒绝和安装后恢复。实验最后再用真实离线 pnpm 核对安装和卸载。

读代码时先看[为什么可以修复一份坏配置](book/408-manageinit.md)，再读[同名包](book/414-hostlookup.md)和[恢复是否真的成功](book/417-installend.md)。包清单、启用列表和实际导出的配置层是三份不同证据。课程不运行任意第三方插件代码。只有本地用户明确输入的 `plugin --profile` 命令可以把参数交给本机 pnpm。

### 模型点名调用写工具，磁盘上会有收据吗

在仓库根目录用 Go 启动[从店铺到收据](docs/labs/tool-activation.md)。测试只读写自己的临时项目。回环服务先请求工具，收到结果后再回答。四个输入分别检查读取价格、拒绝未注册的写入、显式启用和空配置恢复默认值。

```sh
(cd go && go test -v -count=1 ./cmd/dsh -run '^TestShopBundleToDisk$')
```

对比第二行和第四行的日志。`disabled: true` 时只改配置不会重新挂载插件。`config: {}` 会让处于启用状态的文件插件恢复自己的默认值，其中包含写入。沿[第 423 章](book/423-flagrow.md)到[第 425 章](book/425-missingwrite.md)查清楚原因。

### 打印已经获准，为什么没有标签

先跑[店铺换表实验](docs/labs/live-tools.md)。同一个打印请求，店铺在等待审批时或在打印机接单后重新发布工具。先猜下次打印会拿到第 1 号还是第 2 号。

```sh
(cd go && go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$')
```

[第 426 章](book/426-listingid.md)从同名定义开始。[第 429 章](book/429-secondlook.md)追到审批返回，[第 430 章](book/430-inflight.md)解释在途调用，最后核对[原版与课程端的拒绝回执](book/432-errorticket.md)。

### 跨进程恢复

本例使用合成输入，临时目录路径用来演示重启。

```sh
dsh_lesson_store="$(mktemp -d)"
DSH_STORE="$dsh_lesson_store" go_dsh run 'remember 合成订单'
DSH_STORE="$dsh_lesson_store" ts_dsh run recall
DSH_STORE="$dsh_lesson_store" go_dsh replay demo
```

TS 回答 `recall: 合成订单`，Go 回放两个完成的 revision。回放不触发模型调用。

### 从六行事件找回旧报价

不需要模型或真实会话。在仓库根运行，先观察两条可见消息，再查找第一条被遮住的旧记录。

```sh
(cd go && go run ./cmd/query --demo) <<'END'
{"method":"readSurface","params":{"sessionId":"alpha"}}
{"method":"searchEvents","params":{"sessionId":"alpha","query":"blue"}}
END
```

当前视图按 5、3 排列，全文仍会命中 0。读[第 120 章](book/120-twosources.md)逐步构造，或查看[本地查询参数](docs/protocol.md#会话查询的本地入口)。TS 对照可把第一行的括号部分换成 `node dist/ts/query-cli.js --demo`。

### 通过标准输入驱动

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"run","params":{"prompt":"total 2"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"shutdown"}' | go_dsh rpc
```

替换为 `ts_dsh rpc` 可得到同样的响应。第 1 条响应的 `result.text` 为 `total:14`，第 2 条响应的 `result` 为 `null`。详细格式见 [运行时契约](docs/protocol.md)。

### 观察失败回合

```sh
dsh_lesson_store="$(mktemp -d)"
DSH_STORE="$dsh_lesson_store" DSH_AUDIT=1 DSH_MAX_ROUNDS=2 go_dsh run loop
DSH_STORE="$dsh_lesson_store" ts_dsh attempts demo
DSH_STORE="$dsh_lesson_store" go_dsh replay demo
```

第一行 run 以 `round_limit` 失败，TS 仍能读到失败事件链。回放返回空数组。RPC 客户端可在 run 请求传 `"events":true` 实时订阅事件。 [状态约定](docs/protocol.md) · [跨进程中断实验](docs/labs/attempts.md)

</details>

## 检查与贡献

[贡献指南](CONTRIBUTING.md) · [私密报告安全问题](SECURITY.md) · [源码交付清单](docs/publication.md)

原创程序和示例代码使用 [MIT](LICENSE)，原创教程文字和图解使用 [CC BY 4.0](licenses/CC-BY-4.0.txt)。原版 DSH 等第三方代码与素材保留各自许可。复用前请看[许可与来源](THIRD_PARTY.md)。

| 修改范围 | 在根目录运行 | 覆盖范围 |
| --- | --- | --- |
| 课程文字和链接 | `node --test tests/course.mjs` | Go 章节、独立实战与 100 个小实验的入口、任务、验收和链接 |
| Go 实现差距 | `npm run compare:surface -- ../original-dsh` | [协议、配置和功能清单](docs/go-gaps.md)逐项查漏。声明相同还需行为实验 |
| 上游引用 | `npm run compare:book -- ../original-dsh` | [准备固定提交](docs/original-dsh.md#复跑的方法)，核对路径、符号和行区间 |
| 基础课程 | `npm run check:course` | 一次构建，运行课程检查和阶段 01–08 的双端契约 |
| 单个 SDK 行为 | `npm run lesson -- 99` | 例子验证子会话目录重建和 SDK 恢复限制 |
| 教学标签 | `npm run check:snapshots` | 在临时克隆里核对 14 个快照，验证 9 组小课和一组 SDK 练习的失败与通过 |
| 完整回归 | `npm run verify` | 构建、Go 格式、vet、单测、课程和全部本地契约 |

修改共享行为时先用同一输入复现问题。基础用例放在 [课程契约](tests/course-contract.mjs)，SDK 用例放在 [完整契约入口](tests/contract.mjs)，两者复用 [进程与回环 HTTP 夹具](tests/cli-fixture.mjs)。提交时写清预期、实际输出和复跑命令。 [项目约定](AGENTS.md) · [运行时契约](docs/protocol.md) · [实现记录](docs/IMPLEMENTATION.md)

## 与原版的关系

对照基线为 [DeepSeek Harness 841f76d](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079)。基础课程用简化的 journal 和 RPC 教学，进阶实验通过原版 SDK 客户端与真实进程交接验证具体行为。已能创建和恢复 V4 分支，也可在[课程控制器](docs/protocol.md#在活会话里选择控制器切点)截取正在运行的会话。[ACP](docs/labs/acp.md) 已有客户端和文件实测。具体编辑器、任意插件与完整 Web、Desktop 体验仍需单独验证。 [对齐账本](docs/parity.md) · [复跑原版对照](docs/original-dsh.md#复跑的方法) · [源码索引](docs/sources.md)

<details>
<summary>SDK 工具、图片和用量查询</summary>

Go 支持无 CGo 构建。安装 npm 依赖时会安装图片实验使用的 libvips。单独部署时可将库放在 Go 二进制旁边，或选择内置课程编码器。 [图片字节实验](docs/labs/sdk-parity.md#80-怎样对齐图片编码字节)

POSIX 上的 `--profile sdk-minimal` 默认提供 `bash` 与 `read_image`。运行需要目录和总价工具的 SDK 教学实验时，显式设置 `DSH_PROFILE=default`。基础 `run` 和 `rpc` 入口使用教程的工具目录。 [持久终端实验](docs/labs/sdk-parity.md#35-默认工具目录与持久-bash)

已有 SDK 会话可用 `go_dsh usage <session>` 或 `ts_dsh usage <session>` 读取整轮用量。命令沿用 SDK 会话目录设置，运行中的会话也能查到已结束的回合。 [整轮用量实验](docs/labs/sdk-parity.md#30-从持久事件核算整轮用量)

用 `go_dsh usage --session <session>` 或 `ts_dsh usage --session <session>` 读取整个会话的四个累计计数。正在运行的回合中，已结算的模型尝试也会计入。 [会话累计用量实验](docs/labs/sdk-parity.md#31-会话累计用量与样本替换)

用 `go_dsh usage --pressure <session>` 或 `ts_dsh usage --pressure <session>` 查看模型最近报告的提示用量、下一次请求的预测值和当前窗口。 [上下文压力实验](docs/labs/sdk-parity.md#32-上下文压力与压缩后的预测)

用 `go_dsh usage --breakdown <session>` 或 `ts_dsh usage --breakdown <session>` 查看当前系统提示、工具定义和历史消息的结构估价。 [上下文分类实验](docs/labs/sdk-parity.md#33-把上下文拆成三个计数)

</details>

<details>
<summary>可选实验 · 使用实际模型服务</summary>

默认门禁不连接模型服务。已在本地环境配置 `DEEPSEEK_API_KEY` 并选择可用的模型 ID 时，可以手工核对真实 API。用脚本模型跑过同一笔任务后，发送合成 prompt 走真实 provider。

```sh
DSH_PROVIDER=deepseek DSH_MODEL=deepseek-flash go_dsh run 'Reply with ready.'
```

同一命令可将 `go_dsh` 替换为 `ts_dsh`。如果服务使用通用 Chat Completions 接口，在环境里明确提供 `DSH_BASE_URL` 和 `DSH_MODEL`，选择 `DSH_PROVIDER=chat-completions`，不会发送 DeepSeek 专用的 `thinking` 设置。使用 Magpie 等网关时按当前可用模型目录填写。实际模型调用可能计费。 [官方模型与工具示例](https://api-docs.deepseek.com/guides/tool_calls/)

</details>


## 按主题查复跑命令

<details>
<summary>按章节查找 Go 实验和预期结果</summary>

| 你走到哪一步 | 这时你能让代码证明什么 |
| --- | --- |
| [01–05 写出工具循环](book/01-ask.md) | 两次模型请求、两次工具调用为什么留下五条消息。第 05 章后用 `go run ./_work/cmd/shop 3` 跑自己的程序。 |
| [06–08 换成 HTTP 和 SSE](book/06-http.md) | 把一个汉字拆成字节，再打乱两组参数的到达顺序，第二次请求仍能带回正确的结果。第 07 章后运行 `go run ./_work/cmd/quote 3`。 |
| [09–12 恢复和并发](book/09-store.md) | 推翻“模型回答了就一定保存了”，让 B 先完成并给 C 腾出位置，最终仍按 A、B、C 回填。 |
| [13–16 审批、编辑和 SDK](book/13-gate.md) | 两次编辑只批一次。启动真正的 Go 子进程，验证收据与执行完毕之间还差哪些事件。 |
| [17–18 修复代码和分支](book/17-repair.md) | 让 Agent 修复 `Total`，用独立的 Go 测试验收，再从工具执行到一半的历史创建独立会话并续聊。 |
| [19–20 让子任务分头工作](book/19-spawn.md) | 先预留名字，再区分启动回执与最终结果。让两位执行者各跑一次工具循环，`go run ./_work/cmd/team 3` 按来源合并报价。 |
| [21 等到任务树稳定](book/21-tree.md) | 在 Go SDK 进程里拦住子请求，对比第一次 `idle` 和最终 `wait`，再用 `testing/synctest` 把等待、交接与取消分开测。 |
| [22–25 让同一位助手继续工作](book/22-roster.md) | 查名单、等待、发消息、定向中断。进程退出后，为什么能接上一次的报价？在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestControlFlow$'`。 |
| [26–29 读写真实文件](book/26-page.md) | 在 `go` 目录执行 `go run ./cmd/clinic`。刚读完价格代码就有人提交了批注，你写的 Agent 如何保住别人的修改？ |
| [30–32 多文件补丁](book/30-match.md) | 给上面的命令加 `-patch`，切换到 `apply_patch`。再用第 32 章做一次中途失败，区分哪些文件需要重读。 |
| [33–35 收件箱的恢复](book/33-relay.md) | 同一份日志只多留一条 `step/start`，为什么两条输入都不再归还？四次截断，两次重启。 |
| [36–38 子任务退出以后](book/36-worker.md) | 在 `go` 目录跑 `go test -v -count=1 ./cmd/dsh -run '^TestRelayRecovery$'`。让两个进程争同一份日志。强制结束持有者，检查交接后通知只读一次、任务不重派。文件是否重写单独做[第 37 章实验](book/37-outcome.md)。 |
| [39–41 工具检查](book/39-verdict.md) | 为什么工具报错，磁盘上却有刚写的草稿？在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestReviewBoundary$'`，跟到下一份模型请求。 |
| [42–44 回合与检查](book/42-propose.md) | 把新消息卡在输入检查中间，再让停止检查追加一步。最后给已关闭的孩子发送迟到的提示。 |
| [45–47 项目说明](book/45-roots.md) | 现在站在 ui/src，怎么找到项目根，怎么合并两份 AGENTS.md，为什么 425 字节的预算最后发了 526 字节？ |
| [48–50 更新与恢复](book/48-touched.md) | 读到子目录，文件又被修改，重启后怎样只发一次更新？在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep50'`。 |
| [51–53 技能发现与点名](book/51-front.md) | 两个目录各有一份同名技能，谁选版本、谁允许调用？从一份 Markdown 读到 `/price`。 |
| [54–56 加载与撤销](book/54-lookup.md) | 目录发出后修改文件，再让模型与用户分别点名。在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep56'` 看八份请求。 |
| [57–59 搜索进程和输出](book/57-argv.md) | 不提供文件名，让模型先选工具。从带短横线的路径、一次空结果和非文本行开始。 |
| [60–62 找到后再编辑](book/60-sample.md) | 手算目录名额与卡片字节，再在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep62'`，验证两次一模一样的编辑为何一败一成。 |
| [63–65 保存和计量](book/63-locator.md) | 从两个同名文件出发，找出目录归谁管，手算混排文本占多少字节和模型预算。 |
| [66–68 裁剪和回读](book/66-ends.md) | 在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep68'`。进程重启后，同一条旧命中能读到、却搜不到。 |
| [69–71 写清单与提醒](book/69-checklist.md) | 清单面板、未完成任务和回复数分别何时重置？给一份很长的清单留出关键行。 |
| [72–74 比较调用和恢复](book/72-keyorder.md) | 在 `go` 目录运行 `go test -count=1 -v ./cmd/dsh -run '^TestDeep74'`。把计数写在纸上，检查两种提醒是否在第 4、6、7 次请求出现。 |
| [75–77 团队开关、认领和依赖](book/75-teamflag.md) | 在 `go` 目录运行 `go test -v ./internal/team -run '^TestDeep7[5-7]'`。重放旧卡，交换两个执行者到达的顺序，构造一条不能接受的依赖环。 |
| [78–80 重叠、分页和交接](book/78-scopes.md) | 在 `go` 目录运行 `go test -race -v ./learn ./cmd/dsh -run '^Test(Deep)?80'`。观察同一张卡只有一次认领成功，以及另一个进程怎样接着使用它。 |
| [81–83 命令名额、移交和尾部](book/81-jobslot.md) | 在 `go` 目录运行 `go test -v ./internal/jobs -run '^TestDeep8[1-3]'`。先让前台到期，验证副作用只有一次，再丢掉最旧的一批输出。 |
| [84–86 读取、通知与重开](book/84-jobcursor.md) | 在 `go` 目录运行 `go test -v ./internal/jobs ./cmd/dsh -run '^TestDeep8[4-6]'`。检查等待、通知和主动读取，随后更换进程，验证旧编号失去控制权。 |
| [87–89 截止时间、节拍和防抖](book/87-toolclock.md) | 在 `go` 目录运行 `go test -race -v ./harness ./internal/timer -run '^TestDeep8[7-9]'`。把撤销时刻挪到收尾期间，检查最早的原因和最后的交付时间。 |
| [90–93 接入 MCP 工具](book/90-rpcpair.md) | 沿着一条铅笔报价请求，核对乱序回复、翻页和公开名称，再让模型按需加载工具。 |
| [94–97 读取资源和断线恢复](book/94-blobview.md) | 在 `go` 目录运行 `go test -race -v ./internal/mcp`，观察二进制投影、结构错误、流式响应和重连后的一次补发。 |
| [98–101 读取网页](book/98-webroute.md) | 给铅笔找一条价格证据，逐跳检查地址，区分字节、文本与模型预算，再跳过旧价和脚本。 |
| [102–105 并发搜索与引用](book/102-queries.md) | 把两组结果倒序送回，按名次合并。分别检查模型摘要、界面摘录、请求窗口和撤销。 |
| [106–109 会话标题](book/106-firstprompt.md) | 从一条中文消息推导本地标题，检查第二次模型调用的内容、截止时间和跨进程恢复。 |
| [110–113 模型请求里的额外数据](book/110-logscope.md) | 分别授权日志与插件清单，计算连续批次的字节，复现乱序回执和跨进程接续。 |
| [114–119 多层委派](book/114-depth.md) | 报价和税费都创建 math。给两条分支分配名额，重开后找到指定助手并中断一条仍在工作的请求。 |
| [120–130 会话检索与追踪](book/120-twosources.md) | 旧报价在屏幕上消失了，为什么全文搜索仍能找到它？沿六条日志从只读恢复一直走到 SQLite 排序和翻页。 |
| [131–136 给终端接上 PowerShell](book/131-shellscope.md) | 单价 7 为什么第二次就读不到了？用同一段脚本对照独立进程和持久终端，亲手排查回显、半行状态与超时重置。 |
| [137–142 斜杠命令与宿主回执](book/137-slashline.md) | 一句反馈为什么有时被记录，有时送给模型？从 Go 的逐字扫描写到局部覆盖、事件配对和跨回合通知。 |
| [143–151 会话导出](book/143-viewblocks.md) | 用同一份日志做两种导出。先解决 Markdown 排版与工具配对，再处理已提交事件、子任务、附件校验和取消。 |
| [152–163 程序化调用](book/152-ptcroot.md) | 用一个程序读取两份文件，区分声明、作用域、子调用、输出和恢复 |
| [164–177 工作流](book/164-flowinput.md) | 用两位同事完成报价，分开观察任务名额、流水线、结构化回答和后台交付 |
| [178–183 观察后台作业](book/178-watchoffset.md) | 两个观察者查看同一条真实命令，模型仍能独立领取结果 |
| [184–192 存储服务](book/184-storename.md) | 把商品价格保存到磁盘，拆分旧表、隔离坏行并验证批量删除和关闭。 |
| [193–204 会话缓存](book/193-rowstamp.md) | 从一张 7 元价签到原版 SDK 的 14 项状态，验证损坏回退、连续分支和恢复时的写入顺序。 |
| [205–214 授权与凭据](book/205-slotname.md) | 观察模型怎样选择授权来源，用并发写入和取消实验检查记录是否真的生效。 |
| [215–230 浏览器登录与退出](book/215-serviceorigin.md) | 用回环服务验证账号登录、资料与通知，亲手重放回调，尝试在退出后交付旧请求。 |
| [231–248 模型目录与账号推理](book/231-listingpath.md) | 从目录加载走到推理与图片上传，实测能力变化、重启恢复和跨会话退出。 |
| [249–257 官方目录与有效请求](book/249-catalogentry.md) | 用自定义模型表复现目录订阅、缺失凭据、代填来源和跨进程恢复 |
| [258–275 配置编辑与会话选模](book/258-patchorder.md) | 用价格补丁讲清继承、锁和回滚，再让两个会话跨进程切换模型与压缩历史 |
| [276–289 从插件配置到在线设置](book/276-livefields.md) | 做一张可编辑、会脱敏的设置页，用两次保存复现版本冲突，再核对新旧会话的模型请求 |
| [290–305 给会话装配一套工具](book/290-presetshape.md) | 从嵌套配置装配独立的工具和角色，追踪父子继承、并发选择、跨语言恢复和公开字段 |
| [306–321 插件的来源与构建授权](book/306-pluginmention.md) | 从提及插件追到元数据、软件源、候选版本和构建批准，亲手复现镜像误选和过期授权 |
| [322–337 插件开关与实际运行](book/322-bundlecatalog.md) | 从目录、平台和精确授权走到写入、重启与模型资料。在 `go` 目录执行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep337PluginCounter$'` 可先观察两次启动。 |
| [338–349 插件安装与故障恢复](book/338-lookupanswer.md) | 跟一条真实子进程的失败重试，看守护、清单恢复和重新启动。在 `go` 目录运行 `go test -count=1 -v ./internal/plugin -run '^TestDeep349Purchase$'`。 |
| [350–355 让模型管理插件](book/350-checkaccess.md) | 运行回环模型查库存、停用、重启再核对。对照原版的单次审批、分页、失败与回执 |
| [356–371 让运行中的插件更新](book/356-stocklive.md) | 在两个会话切换工具，追踪文件、依赖与实例，再把一次失败的双插件更新逐项恢复 |
| [372–389 从命令行跑一次任务](book/372-oneshot.md) | 追踪 `headless` 单次任务的输入、目录授权、续接、工具事件与退出码 |
| [390–405 启动前查清配置来源](book/390-argprefix.md) | 追一件商品怎样从 7 元改到 12 元，查清是谁覆盖了价格，最后给编辑器生成配置校验规则 |
| [406–417 在启动前管理插件](book/406-plugintail.md) | 给店铺装一个库存插件。跟到安装后的版本核对和启用顺序，亲手验证旧清单恢复后安装树是否也已恢复 |
| [418–425 把配置送进运行中的工具](book/418-appshape.md) | 装好以后启动一次任务。让模型点名使用已经关闭的写工具，沿工具目录、回执和第二次请求检查收据是否真的写入 |
| [426–432 工具换了，旧请求怎么办](book/426-listingid.md) | 店铺在审批期间换了同名工具。沿目录、策略、打印机计数和下一次请求查清谁真的执行过 |
| [433–442 从编辑器启动一个 Agent](book/433-acphello.md) | 沿官方 ACP 客户端走一遍握手、恢复、审批、消息更新和取消。 |
| [443–450 完整 SDK 怎样准备一次交付](book/443-appsection.md) | 换应用、关插件，查清一次模型请求里的说明、能力、时区和最终交付分别由谁负责。 |

[第 450 章后的日程实验](docs/labs/sdk-app.md#6到期提醒怎样进入会话)追踪七项任务为什么只投递了三次。再用停机两年的例子核对补发日期。

</details>
