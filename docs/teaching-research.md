# GitHub 教材调研 · 怎样教清一次回答背后的两次请求

[回到项目首页](../README.md) · [原版 DSH 逐步对照](original-dsh.md) · [已验证范围](parity.md) · [本仓库的可读性复盘](#可读性复盘)

如果读者能运行 `report 3`，却说不清工具的返回值怎样进入第二次模型请求，下一步该读源码、补代码，还是看动画？

**先让读者预测一次失败。** 同一个输入只改一项权限，问他第二次请求还会不会发生。随后运行程序，找到与预测不符的第一个事件，修改自己的代码，最后去原版 DSH 的测试里找它检查同一件事的证据。动画最适合用在读者需要同时追踪两次请求和两个调用 ID 的地方。

2026-12-26 沿四个 GitHub 项目各读了一段连续的练习和实现。下面的外部链接锁定到查阅的提交。调研范围是仓库源码、题目和测试，未执行第三方项目中的模型、Shell 或在线判题。文末另有本仓库 Go 和 TypeScript 进程的实测。

## 四条可以照着走的学习路径

| 项目 | 从哪里动手 | 怎样知道自己学会了 | 对 DSH 教材最有用的做法 |
| --- | --- | --- | --- |
| [Learn Claude Code](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/README.md#L301-L369) | 从一条工具调用读到多工具分发 | 能从返回的内容块判断循环继续还是结束 | 把相邻两版的具体变化放在一起 |
| [Learn Go with Tests](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world.md#L158-L228) | 给已有函数增加一个需求 | 先辨认编译错误，再亲眼看到行为错误 | 让下一条失败的测试决定下一步写什么 |
| [Rustlings](https://github.com/rust-lang/rustlings/blob/e636ebeffee74f77b0bb1d6efa6e3f530447fa51/website/content/usage/index.md#L5-L42) | 修改一份特意留错的练习 | 保存后重跑当前练习，卡住时按需看提示 | 让读者改自己的代码，答案另放 |
| [A Tour of Go](https://github.com/golang/website/blob/821928b3a84aa6ec1bfe648cbfe1c27f556515a5/_content/tour/moretypes.article#L295-L329) | 在示例旁补一个函数 | 测试程序打印第一组不符的输入和结果 | 固定环境，缩小读者要预测的变化 |

### 1. Learn Claude Code 如何让人看见循环

先读 [s01 的五步说明](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/s01_agent_loop/README.zh.md#L37-L86)，再打开 [同章的 `agent_loop`](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/s01_agent_loop/code.py#L96-L126)。试着用手遮住函数下半段。助手消息追加后，如果没有 `tool_use`，下一行应该做什么？如果一次有两个调用，结果又靠什么配对？展开代码，能看到退出条件、每个结果携带的调用 ID，以及整批结果重新进入消息列表的位置。

下一章的 [`TOOL_HANDLERS`](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/s02_tool_use/code.py#L151-L185) 让问题自然变成“同一段循环怎么调用不同的函数”。再到 [s03 的权限检查](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/s03_permission/code.py#L187-L221)，读者已经知道执行动作发生在哪一行，可以判断拒绝应该发生在哪里。

**取舍。** 这种递进适合教学。第一章就执行模型给出的 Shell 命令则要求读者先处理环境和风险，[原课也专门提示了这一点](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/s01_agent_loop/README.zh.md#L120-L144)。DSH 入门更适合先用固定工具，等读者能解释参数、权限和失败回填，再进入真实终端。讲义中的工具协议也要单独核对。这个 Python 示例把结果块放进一条用户消息，[DSH 的内部历史测试](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L512-L520) 则检查 `tool` 角色。两者都可解释配对，序列化格式不能互相套用。

还有一个容易踩的坑。该项目的 [启动说明](https://github.com/shareAI-lab/learn-claude-code/blob/448c75bb596917ad196cc1fb7558f459c5c50fdd/README.md#L340-L369) 把根目录下的 17 章与 `agents/` 下的 12 章分开了。两个入口都有 s01。引用时应说明路径和版本。我们同样可以让主线负责阅读顺序，保留旧课号供查阅和复跑。

### 2. Learn Go with Tests 如何让错误带路

打开 [v1](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world/v1/hello.go) 和 [v2](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world/v2/hello.go)。终端仍然输出问候语，变化是打印前可以直接测试 `Hello()` 的返回值。接着 [书里的姓名需求](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world.md#L158-L228) 先把调用改成传入姓名。旧函数签名不匹配，编译器先报错。补上参数却仍然返回固定文本时，程序能编译，测试才会告诉读者输出哪里错了。对照 [v3](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world/v3/hello.go) 找到让测试通过的改动，再看 [v4](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world/v4/hello.go) 如何提取常量。到 [v7 的测试](https://github.com/quii/learn-go-with-tests/blob/592e9f747e9e851af40eb0a5cb0ac4fe86ef18a6/hello-world/v7/hello_test.go) 仍能找到先前的姓名和空字符串用例。

**取舍。** 引入 Agent 工具时，先保住普通问答，再增加一条必须调用工具的输入。可以请读者依次检查程序能否构建、是否调用了正确工具、下一次模型请求是否看到了结果。单元测试适合定位错误，消息顺序还应通过实际调用方核对。基础 Go 语法可以就地解释，起步时无需掌握整个工程的依赖关系。

### 3. Rustlings 怎样让提示晚于问题出现

对照 [`variables1` 题目](https://github.com/rust-lang/rustlings/blob/e636ebeffee74f77b0bb1d6efa6e3f530447fa51/exercises/01_variables/variables1.rs)、[提示配置](https://github.com/rust-lang/rustlings/blob/e636ebeffee74f77b0bb1d6efa6e3f530447fa51/info.toml#L51-L58) 和 [独立答案](https://github.com/rust-lang/rustlings/blob/e636ebeffee74f77b0bb1d6efa6e3f530447fa51/solutions/01_variables/variables1.rs)。题目已经给出了能观察输出的代码，读者只处理变量绑定。遇到困难时，先读编译器的提示，再看练习说明，最终才需要核对参考文件。[使用说明](https://github.com/rust-lang/rustlings/blob/e636ebeffee74f77b0bb1d6efa6e3f530447fa51/website/content/usage/index.md#L11-L42) 提供自动重跑、手动重跑和练习列表。

**取舍。** Agent 实验也可以按这个顺序给反馈。先问“第二个工具的结果丢了，应该查哪条消息”，提示只指向调用 ID。如果仍卡住，再给出消息追加位置。独立语法题可以从头重做，崩溃恢复实验却需要保留上一进程留下的文件。自动重跑应避免在读者未确认时重复真实工具的副作用。

### 4. A Tour of Go 如何把操作范围缩小到一处

[上一页的示例](https://github.com/golang/website/blob/821928b3a84aa6ec1bfe648cbfe1c27f556515a5/_content/tour/moretypes/mutating-maps.go) 先展示如何更新、删除和查询一个键。[下一页的 `WordCount`](https://github.com/golang/website/blob/821928b3a84aa6ec1bfe648cbfe1c27f556515a5/_content/tour/moretypes/exercise-maps.go) 留下一个能运行的占位实现，读者只换函数体。打开 [`wc.Test`](https://github.com/golang/tour/blob/11c9ad7eadf5e916a1137ad4dcc113f307f27874/wc/wc.go#L9-L29) 可以看到，它按固定输入比较结果，发现不符便输出实际值和期望值，随后停止。检查规则可以直接阅读。

**取舍。** 交互页适合让读者先猜第六个事件，改一个权限条件，再比较实际差异。需要标明数据来源和产生它的命令。预先采集的事件可以逐步回看，浏览器里移动进度条不会重新执行工具。验证重启、文件写入和权限拒绝时仍要运行进程。

## 用同一笔请求检验教学设计

下面是一道可以直接试的对照题。先按 [项目首页](../README.md) 构建，在没有设置其他 `DSH_*` 选项的终端里运行。**先预测，哪一次能进入第二轮，哪一次连工具都不会执行？**

```sh
./dist/dsh-go run 'report 3'
DSH_PROFILE=status-only ./dist/dsh-go run 'report 3'
DSH_MAX_ROUNDS=1 ./dist/dsh-go run 'report 3'
```

<details>
<summary>查看结果、提示和源码</summary>

| 条件 | 应该先看哪里 | 为什么 |
| --- | --- | --- |
| 默认 | 第 6 个事件属于 `call-2`，第 7 个事件是第二次模型请求 | 先算出 3 × 7，再把两个结果交回模型 |
| 只允许查状态 | 第 6 个事件带 `tool_denied`，第 7 个事件仍出现 | 第二个调用被拒绝，拒绝原因也能交给模型 |
| 最多一轮 | 进程退出码为 1，标准错误是 `round_limit`，标准输出为空 | 第一次请求返回了工具调用，但已没有下一轮解释结果，课程在分发前停止 |

先找出“把助手消息写进去”和“追加工具结果”之间的退出条件。沿 [Go 的 `runObserved`](../go/harness/runtime.go) 和 [TypeScript 的 `run`](../ts/runtime.ts) 逐行读。空输出本身只能证明这次运行没有交付成功结果，工具有没有被调用要看执行顺序或独立的调用记录。

</details>

把命令中的 `./dist/dsh-go` 换成 `node dist/ts/cli.js`，再次预测。最后到 [原版 DSH 的工具回环测试](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L492-L520) 找两处独立证据。其一是模型收到两次请求，其二是第二次请求的消息里有带原调用 ID 的工具结果。回到 [原版助手消息与工具执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L548-L585)，核查写入和执行的先后。原版用一个回声工具，本例用两个目录工具。这里能对照的是结果回填机制。原版的调度还涉及 [允许并行的调用怎样按模型顺序结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L43-L83)。

本次在当时的课程工作区用现有构建产物分别运行两端的三种条件，并通过 [四项定向契约](../tests/course-contract.mjs)。

```sh
node --test --test-name-pattern '^chapter (02 round budget|02 tool calls|03 profile|05 HTTP sends schemas)' tests/course-contract.mjs
```

前三项用脚本模型检查事件顺序、轮次和权限。第四项换用本地 HTTP 服务，故意先发编号 1 的工具片段再发编号 0 的片段。测试直接检查两端下一次请求的末尾，确认工具结果仍按 `call-a`、`call-b` 配对。这样即使最后的回答碰巧正确，传错调用 ID 也会暴露。

原版的工具回环测试和课程的 HTTP 对照检查不同问题。按 [复跑的方法](original-dsh.md#复跑的方法) 执行 `compare:upstream` 可以运行原版已有测试。[额外的三方实验](../tests/upstream-http.spec.ts) 分开比较单次文本请求、文件工具的三次观察和八个切点的完整分支种子。对照范围以断言为准。

## 这些做法怎样落进仓库

- [第 01 章](../book/01-ask.md) 从一个错误的副作用计数开始，读者先跑失败测试，再给函数增加一个判断。前七章可只用 Go 标准库推进。
- [第 04 章](../book/04-loop.md) 让读者先数消息，再写循环，再从原版查找发第二次请求的地方。[第 08 章](../book/08-trace.md) 则拦在调用边界核对真实参数。
- [第 05 章](../book/05-policy.md#5同一个-call-2原版给模型看什么)让两次实验都回答 `done`。读者用工具体的计数器发现多执行的动作，再把第二次模型请求逐项对照[原版的真实工具管线](../tests/upstream-turn.spec.ts)。
- [进阶实作](../book/README.md#给-go-开发者的进阶实作) 用 Go 的构建替换机制把一道题放回实际的运行时。每次只换一个文件，跑的是仓库里同一个包。
- [第 17 章](../book/17-repair.md) 把模型给出的答案换成独立的编译与测试证据。故意只说“修好”的模型也进入回归。读者可以从练习目录启动自己的程序。
- [第 19 章](../book/19-spawn.md) 和 [第 20 章](../book/20-delivery.md) 让读者先挡住一个启动回调，再向收件箱发送两次同一个结果。用可控制的输入复现竞态和缺失交付，学习把观察改写成能稳定复现的 Go 测试。
- [反向练习](../book/prove.md) 让读者自己写测试。工具在临时目录里依次改变预算、回填、流式终止或通知处理，显示哪些错误逃过了当前断言。

[第 21 章](../book/21-tree.md)把一条真实的兼容故障拆成两段。先写客户端，保留事件原始字节，重现同名字段的类型冲突。再进入 SDK 服务端，替换实际的等待函数，用 `testing/synctest` 逐次阻塞、唤醒和交接。读者还可以切换四个交付样例，在同一个待交付计数下判断哪种结果能验收。

[独立实战](../book/cart.md)只保留 Go 函数入口和六组验收。读者要自己决定把已查商品放在哪里、锁住哪一段、用什么证明两项单价都可信。保留“答案正确却要拒绝”的例子，避免把一次模型回答正确误判成程序满足需求。

这些是课程设计与可运行性证据。是否真的能让一个新读者学会，还要看他能否独立解释并改掉一个新故障。

## 可读性复盘

以第 450 章完稿时的版本为复盘起点。按目录检查了 450 章、51 个单元和 100 个小课的入口，抽读工具循环、会话恢复、插件与应用交付等章节。实际跑过的路径见[实施记录](IMPLEMENTATION.md#课程与开发计划整理)。这里没有新读者的完成率数据。

### 到底卡在哪里

| 读者正在做什么 | 容易卡住的地方 | 这次怎样处理 |
| --- | --- | --- |
| 刚打开首页，想写一个能改代码的 Agent | 第一次失败后马上面对几十组实验。很难知道什么时候可以停下来检验理解 | [首页](../README.md#从一笔订单到修改代码)只给第一遍的五段路。第 05 章用一次拒绝检查工具循环，第 17 章用独立测试验收修复。复跑命令保留在末尾。 |
| 会写 Go，想直接做一章难题 | `_work` 跳章会填入前面尚未练过的参考答案，网页运行的又是参考程序 | [按问题选章节](../book/README.md#按问题选章节)给出单练方法和回看顺序。[三套编号](lessons/README.md)按命令和工作目录区分。 |
| 正在把练习迁移到真实代码 | `Loop`、`Run` 和 `sdkSession.run` 都像入口。一次模型请求、一次回合和一条 SDK 回执容易混淆 | 先跟[同一笔请求](../book/README.md#同一笔请求读三次)看工具调用，再沿[下面的 SDK 路线](#收据返回时模型启动了吗)定位收据。 |
| 已经能跑测试，却讲不清为什么 | 原版符号和参考答案都有，后半程经常需要在几个文件间还原中间值 | 补四个可以贴入练习测试的例子，分别观察 [193 空值](../book/193-rowstamp.md)、[429 回调](../book/429-secondlook.md)、[433 能力](../book/433-acphello.md)、[450 发布](../book/450-apppresent.md)。 |
| 做完交付，想接着学日程 | 原来只能在仓库里另找日程全文与输入表 | 阅读器内先做[七项任务、三次投递](labs/sdk-app.md#6到期提醒怎样进入会话)，用 Go 断言看收件箱。现在可以继续读[补发实验与原版输入表](labs/calendar.md)，本机阅读器也能直接查看。 |

前 20 章每章都有 Go 代码块。在复盘起点，第 90–450 章有 361 章，只有 1 章含以 `go` 标记的围栏代码块。这个统计只说明读者在哪里能直接看到代码。许多章节已经有完整测试、源码链接和逐步解释。以后优先处理读者必须离开正文才能看懂的状态转折，不要求每章都贴一份答案。

### 收据返回时模型启动了吗

SDK 客户端收到了 `messageId`。要判断此时能否认为推理已开始，先做[第 16 章](../book/16-sdk.md)，再拿一条普通 `session/prompt` 走下面这条路径。遇到大文件先按函数名定位。

1. 在 [sdkSession.admitPrompt](../go/cmd/dsh/sdk_session.go) 找 `recordLocked`、`conn.result` 和 `queueAdmittedLocked`。把事件追加、回执发送和内存排队按调用顺序写下来。再看同文件的 `appendLocked`，判断时间线追加失败后还能否发成功回执。
2. 在 `kickLocked` 找到已有任务或正在维护时的提前返回。输入可以已被接收，模型调用仍要等待。沿 `drain`、`run` 到 [App.RunSDKObserved](../go/harness/app.go)，再到 [runObserved](../go/harness/runtime.go) 找实际请求模型的位置。
3. 读[原版的 send 与 llm.stream](../book/01-ask.md#4对照原版-dsh找真正发出请求的地方)和[客户端交接实验](labs/sdk-parity.md#1-先拿到收据再等结果)。两者都区分入队和调用。第一章 `Ask` 省去收件箱，因此它的调用计数不能直接代替 SDK 的接收回执。再读[第 21 章](../book/21-tree.md)，看为什么父级第一次空闲仍不足以宣布完成。

代码层面，`sdk_session.go` 同时涉及接收请求、写入事件、调度、执行与收尾。后续碰到这里的行为变更，先明确哪个函数拥有状态、哪处持锁、哪一步可能失败，再判断是否值得拆分文件。保留原有调用顺序的测试优先。本轮只提供读法，没有调整运行时结构。

### 以后怎样检查一章是否讲清楚

- **开头给一条会猜错的输入。** 交代上一章已经解决什么，这一次只改变哪个条件。第一次出现的协议词给一句白话解释。初学者能指出输入和预期输出，熟悉 Go 的人能知道该给谁写测试。
- **中间保留一处可以停下来的代码。** 让读者先算一个值、一次写入或一条消息的去向。说明在哪个目录运行，改哪个自己的文件，怎样单独复跑。多文件题在第一次跳转时说清控制权交给谁。
- **结尾对照同一动作。** 原版固定提交上的符号、Go 和 TS 实现、失败测试与修复后的观察要能互相找到。明确哪些是原版限制、课程简化、已知差异和未测场景。
- **最后换题。** 让读者只改一个条件，解释结果为什么变或为什么没变。例如第 450 章把“第二个文件缺失”换成“两个文件都在但复核失败”。若只能回答 `false`，继续追问两次分别停在哪一行，用户有没有看见第一张收据。
