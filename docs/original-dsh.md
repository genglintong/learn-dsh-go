# 按我们写出的每一步，对照原版 DSH

从课程的 `report 3` 开始，沿一笔合成请求做对照。它先请求两个固定工具，再发第二次模型请求。开启会话和尝试日志之后，同一笔 run 还能从另一个进程读取。每一步先确定我们新增了哪个状态、它何时对下一步可见，再找原版承接同一动作的函数。原版基线为 `841f76d3c51966375ebed9b25512ebce4ac02079`。

## 复跑的方法

Go 主线从 [第 01 章](../book/01-ask.md) 开始。[源码导读](../book/reading.md) 按章节索引每个具体符号。下文的 01–10 对应 100 个小实验的十个单元。第 04 章讲两次请求，下文的 04 讲工具可见性。`lesson-04` 是更早的 Git 检查点，内容为持久化。

在课程根目录准备好 `npm ci` 的依赖，并取得原版 Git 对象。先检查源码，再检查实际行为。

```sh
git clone --filter=blob:none --no-checkout https://github.com/deepseek-ai/deepseek-harness.git ../original-dsh
npm run compare:surface -- ../original-dsh
npm run compare:book -- ../original-dsh
npm run compare:rpc -- ../original-dsh
npm run compare:upstream -- ../original-dsh
```

- `compare:surface` 把[差距清单](go-gaps.md)与原版 SDK 协议名、配置声明和包目录逐项比对。这一步能发现遗漏的名称，无法证明实现语义。

- `compare:book` 用 `git show` 读取固定提交。它逐一核对 Go 入门页、主线各章和百个小实验里的符号与行范围，并对 [本机阅读器片段](../book/assets/dsh-excerpts.json) 做逐字比较。教材不依赖 GitHub 网络连接即可展示这些片段。维护者核对变更和 [MIT 许可](../THIRD_PARTY.md) 后，可给命令追加 `--write-excerpts` 重建片段。
- `compare:rpc` 把同一组输入送进课程 CLI 和原版 SDK 传输层，检查有 ID、无 ID 和空 ID 的区别。
- `compare:upstream` 从固定提交导出临时快照，准备 Node 24、pnpm 11 和测试依赖。运行原版已有测试，并在同一进程中调用原版函数、驱动两套 CLI，对照工具作用域、HTTP、分支修补和文件编辑。测试结束清理临时目录。首次运行需要网络。

想看每一步写了哪些代码，先执行各单元的红灯命令。然后例如用 `git diff lesson-01 lesson-02 -- go/harness ts tests/contract.mjs` 读课程的实现增量，再去原版跳到下面标出的函数。

## 01 从一条消息进入运行时

**我们。** 从 `lesson-00` 写出 CLI。boot 直接注入 Model，Go 和 TS 都通过 App 把 prompt 交给 runtime。运行 `hello`，对着事件 `turn.started → model.request → turn.completed` 标出模型依赖的调用位置。 [第 001–010 课](lessons/01-first-turn.md)

**原版。** SDK server 的 query 可以发提示收据或命令确认。再跟到 Agent，找到何时调用 `wake` 启动活动、何时由活动中的输入路径接纳新消息。课程拿到的是整个 run 的最终结果。标出两边第一次确认分别承诺了什么。 [SDK query](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L391) · [Agent 活动边界](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L225)

## 02 跟第二次模型请求

**我们。** 用 Go 的 `runObserved` 和 TS 的 `run` 跟 `report 3`。第二次请求里的顺序是 `user → assistant（两个 call）→ tool（call-1）→ tool（call-2）`。助手消息给 call ID 提供来源，结果随同它进下一轮。最后一轮仍收到调用时直接结束，工具还没有执行。 [第 011–020 课](lessons/02-messages.md)

**原版。** `turn` 建立 step，`step` 内部还可以因请求出错策略而重试。一条 step 可以构造多个 provider attempt，课程的 round 直接以一次模型调用计数。找 `assistant/message` 的写入点，再找 `tools.execute` 如何让 `turn` 进入下一 step。 [turn 起点](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L314) · [step 请求循环](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L422) · [助手消息到工具执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L548)

原版的 `loop.spec.ts` 也从一条排队消息走到 idle，并断言工具结果进入第二次请求。它还检查失败尝试先结算再重试，可以直接与课程的「一次失败立即退出」对读。 [原版 turn 与工具回环实测用例](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L456-L525)

## 03 工具调用进入哪一道门

**我们。** runtime 先验证整批调用 ID。registry 查找工具、检查权限、解码参数，最后才调用 handler。用 `total bad` 让参数失败变成工具结果，再用重复 ID 实验验证整批会在执行前失败。 [第 021–030 课](lessons/03-tools.md)

**原版。** 读 `ToolExecutionPipeline` 的准备、授权、取消和结果结算，再进入 `executeToolBatch`。原版可以让多个执行重叠，并在调度层安排结算。课程按顺序执行。两边都需要区分执行前拒绝、执行期错误和已调用但结果待确认，这分别影响是否可以重试。 [工具管线](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L87) · [调度入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L54)

沿实际 `bash` 调用再跟一层。原版在终端会话中净化数据，Bash 工具从缓冲区取回命令输出，再剪裁 UTF-16 文本。课程两端由命令捕获对象净化同一段数据。用共享夹具比较原版、Go 和 TypeScript 下一次模型请求中的 `tool_result`。 [终端输出实验](labs/sdk-parity.md#36-从终端数据到工具结果)

## 04 schema 可见性怎样跟上当前能力

**我们。** 让 `status-only` 从模型 schema 去掉 `catalog_total`。再让脚本模型强行请求它，验证 dispatch 仍会拒绝。HTTP 请求和 handler 前的检查是两个接缝。 [第 031–040 课](lessons/04-composition.md)

**原版。** 从 sdk-minimal 的 Cordis 配置找一个工具及其上层服务。再跟进 agent 请求头，找它如何比较上次 header 与当前工具集合，并把工具的增加或移除写进相关历史。课程在 boot 注入集合，每次模型调用取当前可见定义。 [sdk-minimal 装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml) · [请求头与工具差异](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L645)

原版测试故意以 zulu、alpha、mike 的顺序注册，再断言 request header 和实际请求都采用规范排序。进一步可通过 `toolOrder` 指定顺序。课程列表依赖启动注册顺序。 [原版工具排序断言](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/tool-order.spec.ts#L74-L100)

### 同一批调用，只改变当前 Agent 的权限

[第 05 章](../book/05-policy.md#5同一个-call-2原版给模型看什么)和这里共用[两组预期](../tests/fixtures/turn.json)。第一组允许两个工具。第二组仍保留全局定义，但当前 Agent 只可用 `catalog_status`。模型第一次仍然请求两个，第二次无论收到什么都回答 `done`。这样可以排除“模型很好说话，碰巧没触发越权”的干扰。

在课程根目录按顺序执行。第一步可单用 Go，第二步需先 `npm ci`，第三步需要[上文准备的原版 Git 目录](#复跑的方法)。

```sh
(cd go && go test -count=1 -v ./learn -run '^Test05Replay$')
npm run build
node --test --test-name-pattern='replays the same scoped' tests/course-contract.mjs
npm run compare:upstream -- ../original-dsh
```

| 入口 | 观察点 | 谁提供模型和工具 |
| --- | --- | --- |
| [Go 测试](../go/learn/05_policy_test.go) | 用 `Guard` 包住记录器，数进入工具体的次数。在模型入口检查两次请求、调用 ID、参数和回填值。用 `./_work` 替换 `./learn` 可验自己的实现 | 学员的 `Loop`、`Guard`、`Catalog` 用同一个脚本模型 |
| [Go 与 TS CLI](../tests/course-contract.mjs) | 检查本机 HTTP 服务真正收到的两份工具声明、第二次请求里的四条消息，以及程序对外的两条结果事件 | 回环 HTTP 只扮演模型，两个程序各自调用注册表 |
| [原版 AgentLoop](../tests/upstream-turn.spec.ts) | 在固定提交里创建 Agent，检查模型适配器收到的声明和消息、工具体计数、两步一次回合与 `tool/result` 错误码 | 原版的 MockAdapter 播放相同调用。实验注册两个固定业务工具，原版负责作用域、调度、记录和上下文投影 |

只有第二组的 `call-2` 遇到拒绝。课程返回 `tool_denied`，原版记录 `UNKNOWN_TOOL`，送到模型的是 `Error: unknown tool "catalog_total"`。三端都保留两个 ID，下一次请求的四条普通消息都是用户、助手、工具、工具。这里只对照角色、工具名称、参数、ID、结果和是否出错。原版的系统提示和协议封装另计。课程 CLI 的观察点在进程外，工具体次数由 Go 练习和原版两个进程内计数器单独证明。这里没有声称上游自带报价工具，也没有用任一方的最终答案替另一方验收。

## 05 Session 的可恢复性来自哪里

**我们。** Go 写入 `remember synthetic-order`，退出再用 TS 的 `recall` 读回。从已发布的 revision 重建 transcript。文件里的 events 描述过程，messages 参加下一次模型请求。 [第 041–050 课](lessons/05-session.md)

**原版。** SessionEvent 是上层统一约定，存储实现可以更换。模型能看见什么由会话 surface 和事件投影决定。课程的 App 直接收集成功记录的 messages。比较换一个存储后端时哪一层要变，哪一层仍能按同一事件顺序消费。 [原版 Session 类型](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts) · [原版 JSONL 承诺](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/README.md)

第 30 阶段用同样的重启方法分别读会话引用与模型请求缓存。原版和两端都从源对象及变换策略推导缓存键，续轮检查实际发送字节，损坏变体从源对象重建。对照变体键和 Files 租约各自如何查找，理解换语言后为何能命中同一份请求字节。 [跨重启复用图像变体](labs/sdk-parity.md#25-跨重启复用请求图像变体)

第 59–61 阶段沿用重启实验来读目标状态。先对照哪些变更进入时间线、为什么打开会话后需要显式恢复，再挂起旧目标的 HTTP 请求，同时提交另一个目标。最后用同一个过期修订号分别试完成与暂停，比较工具在哪里检查调用者权限。 [目标回合](labs/sdk-parity.md#54-目标怎样自动推进及恢复) · [查询结算](labs/sdk-parity.md#55-目标被清除或暂停时怎样结算查询) · [目标工具权限](labs/sdk-parity.md#56-目标工具怎样区分人的指令与自动回合)

第 62 阶段把目标工具的门槛接到系统提示。原版按片段名称对照已入场指令，并据当前组合排序工具。课程双端从同一份磁盘事件恢复片段与工具声明，看更新如何在两种模型路由上进入不同的报文位置。 [目标提示实验](labs/sdk-parity.md#57-目标提示怎样跨重启更新)

第 85–86 阶段把会话里的内容引用跟到实际像素。对比 `detectImage` 与 `PrepareImage` 的验证顺序，再对比 `normalizeImage`、Go 的 libvips 绑定和 TypeScript 的 Sharp 管线。损坏动画在产生引用前失败。有效动画、嵌入 ICC 和默认 CMYK 的夹具继续比较落盘字节与模型预览。 [图片编码实验](labs/sdk-parity.md#80-怎样对齐图片编码字节) · [动画和色彩实验](labs/sdk-parity.md#81-动画首帧和内嵌色彩如何保存)

第 87 阶段从原版的 `resume` 追到 V4 日志，比较源目录取自哪里、原版何时获取写句柄，以及课程如何把零起始事件交给原有投影。最后换回原版，检查它能否从同一工具事件及用户历史继续发请求。 [会话交接实验](labs/sdk-parity.md#82-原版会话文件怎样跨进程交接)

第 88 阶段从原版 `JsonlSessionPersistence.create` 追到第一次发布。把两个进程的内存会话、磁盘写句柄和模型请求分别对照，再追踪编码后的 `sessionId` 如何用作目录名、原始值如何保存在日志和 Messages 请求头。 [新建会话实验](labs/sdk-parity.md#83-新会话何时发布原版日志)

第 89 阶段对照 `encodeMaterialization` 和 `readZstdPrefix`。先验证压缩后 header 仍独占一帧，再向末尾追加一个缺字节的帧，观察已解出的完整事件什么时候重写。最后破坏完整帧的校验和，检查三端如何拒绝恢复。 [压缩会话实验](labs/sdk-parity.md#84-怎样从压缩日志恢复完整事件)

第 90 阶段从 Agent 循环的恢复入口跟进 `Session` 构造和 `AgentModel.select`。观察中断终态、恢复标记和新选择的落盘次序，再从下一次 Messages 请求检查推理档位。 [恢复与模型选择实验](labs/sdk-parity.md#85-恢复时怎样保存待生效的模型)

第 91 阶段从原版的历史代际打开路径进入 `observeRestart`、`remapV3References` 和 `liftToolResult`。先看旧步骤是否已经结束，再对照新文件里的标题引用、工具调用 ID 和会话继续写入时的系统首条消息。 [V3 迁移实验](labs/sdk-parity.md#86-旧-v3-会话怎样发布为-v4)

第 92 阶段对照固定的 V3 事件词表与 V4 的事件目录。按 `namespaceV3OpaqueEvent` 追踪旧扩展的名称、物理引用范围和不透明正文，核对它与当前会话消息之间的隔离。 [V3 扩展事件实验](labs/sdk-parity.md#87-旧扩展事件怎样保留自己的含义)

第 93 阶段把对照从事件信封推进到消息正文。读 `migrateV3EventContent` 和 Messages 的 `serialize`，比较正文命名、工具定义准入和实际入模失败三个时点。 [V3 消息块实验](labs/sdk-parity.md#88-旧消息块何时能进入模型请求)

第 94 阶段对照系统提示投影的 `needsRebuild` 和恢复之后第一次提示的 `systemUpdates`。第 95 阶段从 V2 迁移器的 `emitSystem` 开始，跟同一条提示越过两代格式，再校对请求头和工具更新的序号。 [旧系统提示实验](labs/sdk-parity.md#89-旧系统提示怎样在续轮前重建) · [V2 请求头迁移实验](labs/sdk-parity.md#90-v2-请求头怎样迁移成系统消息)

第 96 阶段沿原版 `transformReleasedRun`、`transformMessage` 跟踪分片的来源区间。第 97 阶段沿 `normalizeLegacyMessage` 和 `legacyMessageId` 对照 V0 的平铺消息，以及没有旧 Inbox 收据的历史如何进入续轮。 [V1 分片迁移实验](labs/sdk-parity.md#91-v1-助手分片怎样并入消息) · [V0 消息迁移实验](labs/sdk-parity.md#92-v0-平铺消息怎样恢复身份)

第 98 阶段从原版迁移器的 `sourceCut` 与 `cut` 找继承边界，确认补写中断终态时两者为何不同。 [继承边界实验](labs/sdk-parity.md#93-带继承历史的-v3-边界怎样移动)

第 99 阶段读原版 `prepareCatalogFacts` 和 `historicalChildCatalogSource`，看父会话如何使用子文件证据。再到 SDK 的 `createSession` 核对子会话身份怎样影响直接恢复。 [子会话目录实验](labs/sdk-parity.md#94-旧父会话怎样补齐子会话目录)

## 06 中断时，磁盘上哪些证据可信

**我们。** 挂住两个进程的模型，让它们从同一个 revision 出发。用临时文件、同步和无覆盖链接竞争发布。只有一个成功，另一方识别出提交冲突。第 08 阶段还会保留中断尝试供查询。 [第 051–060 课](lessons/06-journal.md) · [中断实验](labs/attempts.md)

**原版。** JSONL 模块还要处理旧格式、代际切换和写入协调。恢复逻辑会扫描开放的 turn，合成已记录到一半的工具调用和收尾事件。比较「工具开始已记、结果没记」这一刻，原版投影合成结果，课程保留未闭合状态。 [存储模块](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts) · [openTurnClosers](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53)

## 07 请求体如何进入 provider

**我们。** 把脚本模型换成指向回环服务的 adapter，捕捉第二次 HTTP 请求体。课程走 Chat Completions，工具结果消息用 `tool_call_id` 关联调用。 [第 061–070 课](lessons/07-provider.md)

**原版。** 固定版 DeepSeek adapter 实现 Messages 协议。`messagesApiRoot` 管基址，adapter 还处理认证、扩展和出站请求政策。找原版的工具结果块，和课程的 `role:"tool"` 消息画在一起。两种表示都需要将结果对应回原调用。 [原版 Adapter](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L22) · [Messages 基址](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/messages-api.ts#L14) · [请求序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts)

三边都用合成的 `report 3`，回环服务返回 `Hello 世界`。原版 adapter 发到 `/anthropic/v1/messages`，我们的 CLI 发到 `/chat/completions`。把请求体各自摘出一条用户消息，可以直接看见块数组与字符串的差异。

```text
原版 adapter  {"role":"user","content":[{"type":"text","text":"report 3"}]}
课程 Go / TS  {"role":"user","content":"report 3"}
```

对照命令使用固定上游的测试 helper 和两个真实的回环端口。它运行 adapter 与完整课程 CLI 的 HTTP 请求，原版工具回环由它自己的 loop 测试另行覆盖。 [三边 HTTP 对照用例](../tests/upstream-http.spec.ts)

## 08 流式协议先分层再比较

**我们。** 把一个中文字符拆成两个 IO 块，再把工具参数拆成两条 SSE data。先恢复帧，再按工具 index 组装，遇到 `[DONE]` 返回完整消息。 [第 071–080 课](lessons/08-sse.md)

**原版。** `parseSse` 产出带类型的 Messages 事件，`translate` 再把它投影成内容块、增量和终态。原版的终止事件是 `message_stop`，它还区分心跳和内容推进。分别在我们的实现和原版画出「字节 → 帧 → 内容块 → 完成」的位置。 [解析事件](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13) · [投影内容块](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L111)

## 09 用同一组字节跑原版传输层与课程 CLI

先完成 [第 081–090 课](lessons/09-rpc.md)。这次把同一组字节送进我们完整的 Go、TS CLI，同时执行固定版 SDK 的原始 `JsonRpcLineTransport`，配上含相同 echo 行为的合成 handler。执行代码从 Git 对象读入临时目录。

```sh
git clone --filter=blob:none --no-checkout https://github.com/deepseek-ai/deepseek-harness.git ../original-dsh
npm run compare:surface -- ../original-dsh
npm run compare:book -- ../original-dsh
npm run compare:rpc -- ../original-dsh
```

| 输入 | 课程 Go、TS CLI | 原版 SDK transport |
| --- | --- | --- |
| 非法 JSON 行 | 返回 `-32700`，继续读下一行 | 丢弃此行，继续读下一行 |
| 字符串 ID 和中文 prompt | 保留 ID，文本完整 | 保留 ID，中文拆成两个输入块也能还原 |
| 省略 ID | 执行，返回通道安静 | 进入通知 handler |
| 显式 null ID | 作为请求，返回 `id:null` | 进入通知 handler |

上一组比较的是传输层。再启动同一 commit 对应的官方发行包 `0.2.3-alpha.3`，使用 `sdk-minimal` 走完整请求。在单独临时目录用 Node 24.22.3 和 pnpm 安装官方包。下面的命令从课程根目录执行，只向回环模型发送合成 prompt。

```sh
dsh_original_install="$(mktemp -d)"
printf '%s\n' '{"name":"dsh-original-compare","private":true}' > "$dsh_original_install/package.json"
pnpm --dir "$dsh_original_install" add --ignore-scripts @deepseek-ai/dsh@0.2.3-alpha.3
npm run compare:official -- "$dsh_original_install/node_modules/@deepseek-ai/dsh/lib/bin.js"
```

如果运行课程的 Node 还是 22，把一个 Node 24.22.3 或该发行版支持的更新版本可执行文件作为最后一个参数传给 `compare:official`。探针用临时 DSH 配置及工作目录，目的是把原版进程、stdio、回环 HTTP 和 session 文件连成一条证据链。 [原版发行版](https://github.com/deepseek-ai/deepseek-harness/releases/tag/dsh-v0.2.3-alpha.3) · [发行包探针](../tests/official-sdk.mjs)

```text
课程  run(events=true) → run/event... → run result → replay
原版  initialize → session/prompt receipt → session.event...
      → session/wait result={} → shutdown result={}
```

实测原版发出一次 `POST /v1/messages`，返回 `Hello 世界`，观察到了 `request/header`、`request/context`、`assistant/message`、`turn/end` 和会话 JSONL。我们的 `turn.completed` 表示 loop 完成，最终 run result 才确认本次应用调用成功。接着看原版 server 为什么需要独立的等待方法。 [原版传输分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L207) · [原版 server 等待语义](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L470)

第 09 阶段把验证再推进一层，直接用原版 SDK 驱动我们的 Go 和 TS。可以复跑收据、空闲屏障、Messages 工具回填和跨语言恢复。 [官方 SDK 对齐实验](labs/sdk-parity.md)

## 10 合起链路，把未知留在证据里

**我们。** 注册标签扩展，从旧快照开始写到真实 schema 与 handler 都生效。再在第 08 阶段让两种语言观察同一个挂起请求。依次标记已到达进度、已发出 HTTP、已计算答复和已发布会话 revision。 [第 091–100 课](lessons/10-capstone.md) · [中断实验](labs/attempts.md)

**原版。** Agent 用活跃流尝试和持久化事件记录请求进度。重复或中止的 step 需要单独结算。课程保存的是执行元数据，通过带 attemptId 的 revision 判断已提交。读中断分支，找到原版可以保留的部分助手块，以及它怎样区分记录助手消息和记录失败尝试。 [原版活跃流开始](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L460) · [原版中断结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L480)

## 让原版重新打开分支

先按[第 09 阶段的安装步骤](#09-用同一组字节跑原版传输层与课程-cli)准备官方包。保留同一个终端里的 `dsh_original_install`。若当前 Node 版本不满足官方包要求，把 `DSH_TEST_GOAL_NODE` 换成兼容版本的可执行文件路径。

```sh
npm run build
DSH_TEST_GOAL_BIN="$dsh_original_install/node_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$(command -v node)" \
node --test --test-name-pattern='official fork round trip' tests/contract.mjs
```

预期两项都通过。每次由官方进程写父会话，课程一端从工具已开始的位置截取，官方进程再恢复子会话。回环服务检查切点前的 7、补出的错误工具结果和新问题，切点后的 9 不可见。`DSH_TEST_GOAL_BIN` 决定是否注册这两项官方实验。若省略 `DSH_TEST_GOAL_NODE`，默认使用当前 Node。`fork-seed` 的事件数组相等无法独自证明可恢复。

想亲手跟一次 Go 调用，按[第 18 章](../book/18-fork.md)做。真实落盘实验使用隔离目录，普通日志和 Zstandard 日志的双向交接另由 [Go 与 TS 进程用例](../tests/contract.mjs) 覆盖。

## 控制器选哪个切点

存储拿到事件，只知道最后写到哪一行。控制器还要决定用户想从哪个时刻继续。运行 `npm run compare:upstream -- <原版 Git 目录>` 时，[控制器实验](../tests/upstream-controller.spec.ts) 先让两个课程进程分别写一段包含目录变化的历史。再把各自的历史交给固定提交里的 `SessionCommandController.fork`。比对默认边界、指定工具切点和指定最后一条时的种子、来源信息以及观察对象释放。

实验保留原版选择切点的 [`latestCompletedPrefixBoundary`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L71-L85) 和修补逻辑，以测试替身提供观察与装配服务，在创建 Agent 前接住参数。父会话正在工作时怎样读取快照，由[两端真实进程](protocol.md#在活会话里选择控制器切点)另验。官方 SDK 能重开离线子档，与直接在官方 SDK 请求 `session/fork` 是两件事。

## 子任务的启动与交付

先看[三方测试](../tests/upstream-delegation.spec.ts)。它注册原版 `spawn` provider，核对不继承父会话和不提供种子。再对固定输入调用原版 `SiblingNameReservations.reserve`，在两端的首个模型回复里发出同样的八个请求。用回执和真正到达子模型的四份任务，检查保留名、长度、重名及自动跳过已分配的序号。

通知部分调用原版 `createSettlementMessage`，显式选择不可追问的任务。分别给成功与失败的输入，逐字段比较 Go、TS 返回的 `source` 和 `content`。原版的助手输出折叠和通知构造测试也在 `compare:upstream` 里。该比较直接调用固定提交的函数，未启动原版完整子代理树。

```sh
npm run build
node --test --test-name-pattern='chapter 08 delegation' tests/course-contract.mjs
```

这组双端测试额外设置了明确的等待关系。父模型先看到启动回执，快任务才能结束。父模型先看到快任务的通知，慢任务才能结束。另一个请求让父模型报错，观察尚未返回的子请求是否断开。运行路径与限制见[委派协议](protocol.md#委派一个只读子任务)。

## 原版客户端怎样观察一棵任务树

[第 21 章](../book/21-tree.md)从接收端和发送端各复现一次丢失通知的风险。原版高层调用观察 [`session.status`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/api.ts#L293-L301)，普通输入的父会话空闲时就会结束本次观察。[低层客户端](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/client.ts#L467-L486)可以订阅一棵任务树，配合[服务端 wait](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L469-L491)等本轮后代工作稳定。只订阅并不会自动延长高层调用。

在仓库根执行。前两行只跑课程端，后两行需要本机已安装固定版 `@deepseek-ai/dsh@0.2.3-alpha.3` 和 `@deepseek-ai/dsh-sdk-client@0.2.3-alpha.3`。将示例目录换成对应软件包位置，使用能启动官方发行包的 Node。比较的是本机进程，模型端只连接回环服务。

```sh
npm run build
node --test --test-name-pattern='chapter 10 SDK spawn' tests/contract.mjs
DSH_TEST_SUBAGENT_BIN=/path/to/dsh/lib/bin.js DSH_TEST_SUBAGENT_NODE=/path/to/node node --test --test-name-pattern='chapter 10 SDK spawn' tests/contract.mjs
npm run compare:sdk-client -- /path/to/dsh-sdk-client
```

1. [三方共用的测试](../tests/contract.mjs)让子请求停住，先等父会话第一轮结束。核对启动通知、子档说明、父档目录、回执、交付消息、第二个父回合和 `wait`。输出因长度上限中止时，已有文字仍可送达。
2. 用一个程序写完父子档，换另一个程序恢复。三方六个有向组合均检查根会话保留交付、子 ID 不能单独恢复、再次申请同名不启动新孩子。其中 TS 写 Go 读还使用压缩日志。恢复不承诺接手在途请求。
3. [官方客户端验收](../tests/sdk-client-parity.mjs)实际调用 `subscribeSessionTree`、`prompt` 和 `request('session/wait', …)`。客户端同时提交无关任务，父子订阅应过滤它。两个课程端还单独验证忙时先收到 B，父模型读到 B 后才放行 A，以及关机时中止正在等待的子请求。

这里使用三个插件，子会话不获得工具权限。增加控制工具要换下一个配置。详见[契约边界](protocol.md#在-sdk-里等待父子会话)。

## 在线分支的三方实验

[第 24 章](../book/24-followup.md) 对照 [配置](../examples/fork.patch.yml) 和 [三方断言](../tests/sdk-child-fork.mjs)。先在仓库根目录构建。前两行只需要课程端。第三行把两个路径替换为固定发行包 `0.2.3-alpha.3` 和能运行它的 Node。模型固定在本地回环，不需要真实密钥。

```sh
npm run build
node --test --test-name-pattern='chapter 10 SDK child fork ' tests/contract.mjs
DSH_TEST_SUBAGENT_BIN=/path/to/dsh/lib/bin.js DSH_TEST_SUBAGENT_NODE=/path/to/node node --test --test-name-pattern='chapter 10 SDK child fork ' tests/contract.mjs
```

双端共 10 项，加入原版共 18 项。每端分别跑首回合、已有回合、同批 spawn 和 fork 三项，再逐一配对验证写盘、关闭、从父档恢复、追问和结算。测试比较实际模型输入、子档事件、在线事件和父级收件数。上游切点见 [completedTurnPrefix](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent-fork-in-process/src/index.ts#L46-L53)。未验证长历史压缩、切换模型、跨多级代理和任意并发中断。

## 四个子任务控制工具

先在 `go` 目录跑 `go test -v -count=1 ./cmd/dsh -run '^TestControlFlow$'`。再回仓库根目录运行三方比较。前两条只需仓库依赖，最后一条需要前述官方发行包。仅当指定了原版程序时测试标题才会出现 `Original`。`DSH_TEST_AGENT_TIMERS=1` 额外让三个程序分别走完一次真实的 10 秒等待。

```sh
npm run build
node --test --test-name-pattern='chapter 10 SDK controls' tests/contract.mjs
DSH_TEST_AGENT_TIMERS=1 DSH_TEST_SUBAGENT_BIN=/path/to/dsh/lib/bin.js DSH_TEST_SUBAGENT_NODE=/path/to/node node --test --test-name-pattern='chapter 10 SDK (spawn|controls)' tests/contract.mjs
```

[共用脚本](../tests/contract.mjs)用相同的 [control.patch.yml](../examples/control.patch.yml) 和回环 HTTP 场景启动官方、Go、TS 三个独立进程。以下四次改变每次只动一个条件。详细输入、原版符号、Go 代码和练习见每行的章节。

| 改变什么 | 原版位置 | 课程端怎样让错误显形 |
| --- | --- | --- |
| [查完再派一个](../book/22-roster.md) | `reserve`、`capacityOf`、`statusOf` | 上限为 1。先验证被拒绝，归还名额后仍能找到旧名字，库存任务只启动一次。缺查询插件另验 |
| [改变消息顺序](../book/23-wake.md) | `waitForInput`、`agent.inbox.nextStep` | 先来后等、先等后来都返回 false，下一次模型请求只读到一次。另排的新用户回合不能唤醒它 |
| [更换第二个进程](../book/24-followup.md) | `deliverToMember`、`restoreTarget`、`resolveCreationAncestry` | 写者和读者分别选择官方、Go、TS，九种组合都检查身份、消息顺序与子模型上下文。另测活动中插入、向父级显式报告及变造文件头 |
| [只停掉一个请求](../book/25-interrupt.md) | `activation.ancestors`、`keepInbox` | 目标 HTTP 请求断开，兄弟仍等待，父级收到准确结束原因。追问原来的孩子能再完成一次。另验停用工具、自停、越权和不存在的目标 |

[协议边界](protocol.md#用模型工具控制本地子会话)列出只在课程端支持的参数范围。模拟模型是为了安排可重现的到达顺序，检验真正的宿主循环、文件和 HTTP 连接。它不衡量某个外部模型会不会自行选中这些工具。

## 真实文件的三方对照

先在 `go` 目录运行 `go run ./cmd/clinic` 和 `go run ./cmd/clinic -patch`。这两条命令把 [Go 文件工具](../go/internal/project/tools.go) 直接注册到 `RunSDKObserved`。`go test -v -count=1 ./cmd/dsh -run '^TestProjectRepair$'` 再走 Go SDK 子进程、回环 HTTP 和独立编译器。三种入口分别适合看工具循环、文件提交和跨进程边界。

回到仓库根目录。只跑本仓库时，第一组命令就足够。

```sh
npm run build
node --test --test-name-pattern='chapter 10 SDK project' tests/contract.mjs
```

对比官方程序需要安装与基线相同的 `@deepseek-ai/dsh@0.2.3-alpha.3`。最后一项模块路径指向同版本 `@deepseek-ai/dsh-hooks-claude-code` 的入口。省略该变量会少掉官方命令 Hook 实验。仅设置前两项不会让所有测试都调用原版，标题中出现 `Original` 才表示那一项实际启动了官方程序。

```sh
DSH_TEST_PROJECT_BIN=/path/to/dsh/lib/bin.js \
DSH_TEST_PROJECT_NODE=/path/to/node \
DSH_TEST_APPROVAL_HOOK=/path/to/dsh-hooks-claude-code/lib/index.js \
node --test --test-name-pattern='chapter 10 SDK project' tests/contract.mjs
```

### 首次进入项目时固定哪条路径

原版 [HarnessSdkJsonRpcServer.createSession 的目录解析](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L708-L731) 在有文件服务时调用 `fs.resolve` 和 `fs.processPath`。[工作目录投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/working-directory/src/index.ts#L109-L120) 以会话头的 `cwd` 初始化，随后跟随 `workspace-root/change`。

三方实验把 `entry` 指向 `project`。第一次读取前新建会话。核对磁盘头里的 `cwd` 已经指向 `project`，改掉入口链接后第二次仍读到原文。Go 在 [sdkSessionStorage.open](../go/cmd/dsh/sdk_native_create.go) 固定目录，TS 在 [SDKTimeline.open](../ts/sdk-timeline.ts) 解析。另有 Go 与 TS 的独立防护测试，把已记录的工作目录的一层祖先换成链接，再次读写都要拒绝。后者没有据此推断原版沙箱的行为。

### 怎样判分

[共享脚本](../tests/contract.mjs) 给三个独立程序各建临时项目、SDK 数据目录和同一份合成输入。脚本替代的是模型的选择。运行时自己的 SDK、工具调度、消息、真实路径、读写和再次请求都在场。检查四个层次。

| 干预 | 原版和课程端共用的判据 | 对应章节 |
| --- | --- | --- |
| 减一个字节，尝试空白行、二进制和坏 UTF-8 | 比较带行号的文本、`meta.lines`、错误码、流式阈值、续读位置和下一次请求 | [26 分页](../book/26-page.md) |
| 在多处替换美元符号，把修改相隔两千行 | 拒绝歧义时磁盘不变。明确全部替换时核对字面值、CRLF、差异位置和工具顺序 | [27 替换](../book/27-literal.md) · [28 创建](../book/28-publish.md) |
| 同时写、等长改动后重置 mtime、切目录、三端互开旧日志 | 只许一个写者成功。新会话能看到工具历史，仍要重读。只读配置移除三种修改工具 | [29 冲突](../book/29-observe.md) |
| 把同一项的两个片段拆成两次更新 | 前者匹配失败，后者先产生 b 再产生 c。确认来源行号和两份差异 | [30 匹配](../book/30-match.md) |
| 第一项新建，第二项旧行错误，第三项找不到锚点 | 汇总两条拒绝，第一项连目录都不能建。另验移动到已有目标时也需要读取依据 | [31 预检](../book/31-preview.md) |
| 第一项创建文件，第二项要求它是目录 | 保留第一项、跳过第三项。SDK 收到 `stopped`，模型收到完成、失败与跳过清单 | [32 提交](../book/32-commit.md) |

项目边界和符号链接拒绝另做课程端断言。这些本地约束不能用来推断原版未装配沙箱时的能力。读完 [限制和配置](protocol.md#sdk-项目文件工具)，再看[对齐证据](parity.md#go-实作主线的验证边界)。

## 进程退出时的交接

先在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestRelayRecovery$'`。[Go 实验](../go/cmd/dsh/sdk_handoff_test.go)在父级第二次 HTTP 请求到达后才允许库存子任务结束，在结算通知已入队、父级仍被 HTTP 阻塞时结束测试自己的 SDK 进程。原写者仍活着时竞争失败。接手者单独恢复不发请求，再问一次只交付一次，并保留同一消息 ID。

### 从单端走到三端

在仓库根目录运行。默认只使用本仓库中的 Go 和 TS。

```sh
npm run build
node --test --test-name-pattern='SDK (recovery|family|settlement|lease )' tests/contract.mjs
```

加上与基线相同的 `@deepseek-ai/dsh@0.2.3-alpha.3`。最后两个文件取同版本 `@deepseek-ai/dsh-bash-sandbox` 和 `@deepseek-ai/dsh-permission-presets` 的构建入口。它们只用于让原版加载权限预设，课程端没有借用这些模块。实际运行在 macOS，原版使用 Node 24。

```sh
DSH_TEST_SUBAGENT_NODE=/path/to/node \
DSH_TEST_SUBAGENT_BIN=/path/to/dsh/lib/bin.js \
DSH_TEST_PERMISSION_BASH=/path/to/dsh-bash-sandbox/lib/index.js \
DSH_TEST_PERMISSION_PLUGIN=/path/to/dsh-permission-presets/lib/index.js \
node --test --test-name-pattern='SDK (recovery|family|settlement|lease )' tests/contract.mjs
```

[共享脚本](../tests/contract.mjs)中的箭头左边是写者，右边是接手者。`Original` 才代表实际启动官方进程。下表列出实验选择的故障位置和观察方式。所有数据都是脚本生成的临时项目、消息、模型回答和 V4 文件。

| 从哪读 | 如何停下或干预 | 接手后核对什么 |
| --- | --- | --- |
| [33 回执](../book/33-relay.md) | 父级连续发消息，扣住子级 HTTP。Go 与 TS 在回执后可直接停进程。原版还要等可读的收件箱插入 | 实际 `SIGKILL`。3 × 3 种组合逐条查原消息 ID、出现次数和后续请求，没有凭空补出从未交付的回答 |
| [34 认领](../book/34-reclaim.md) · [35 开步](../book/35-prefix.md) | 用两次发送产生真实日志。进程退出后只保留到出队、开步、第一条输入或两条输入。前缀截取只能用于测试副本 | 3 个程序各查四个前缀。认领后未开步再做 6 个异端交接。都要再打开修过的日志，不能吞掉或重复归还 |
| [36 文件权限](../book/36-worker.md) | 父级读完、子级盲改、自己读改、父级再改。另测仅开放读取。再装权限服务 | 先看工具表再查磁盘。三种预设比较子会话头之后的事件次序、来源和批准策略，工作区只读预设另经 6 个异端交接 |
| [37 未知结果](../book/37-outcome.md) | 写出初稿，保留到已开始但无结果，加一次人工修改。另模拟调用尚未开始且没有文件 | 3 × 3 检查 `TOOL_OUTCOME_UNKNOWN` 的来源、次序和独立文件读取。三端各验 `TOOL_NOT_STARTED` 没有来源序号 |
| [38 写权](../book/38-lease.md) | 根会话仍在写时让另一进程尝试恢复，然后结束原写者。库存结果已经入队 | 3 × 3 检查竞争期间日志未变、写者死亡后可接手、锁文件身份稳定、通知交付一次、库存任务没有重派 |

### 在第二笔审批时关掉进程

先做[第 37 章第四节](../book/37-outcome.md#4三张写入申请第二张还在等你点头)。原版 [`startCall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L154-L164) 先记录调用，再检查执行条件。[结果修补](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L157-L192) 区分已开始和未开始。再跟 [modelSelectionProjectionDefinition](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L73-L90) 检查下一次模型请求。

[九对交叉恢复](../tests/sdk-interrupted-writes.mjs)由原版发行包、Go、TS 各写一次，分别交给三种接手者。写者进入第二笔审批，确认日志已有开始行后直接强停。接手者恢复后退出，再开一次才读回文件。三方都没有重放写操作，历史里的第二笔是未知，第三笔未开始。还验证了切换到 Flash 后关闭思考时，前一轮的 Pro 请求与工具结果仍按顺序保留。只测固定工具、固定模型与本地回环服务。

### 把通知的写入时刻提前一行或推迟一行

[第 38 章](../book/38-lease.md)现在有三个独立的检查点。单独复跑时将上面的筛选条件改成 `'SDK (settlement |lease |recovery .*protects a live parent)'`。只需提供前两个原版环境变量。

1. [库存收据](../tests/sdk-settlement.mjs)让孩子执行 `write`，再答复父级。正常结束各测一次。在忙碌父级的收件箱写入前、写入后分别保留一份日志前缀。每种时点都做原版、Go、TS 三乘三接手，合计 21 项。保留前缀的实验只改临时副本。两次重开都能等到空闲，文件身份、修改时间和子档保持原状。父档没有入队记录时，两次追问均看不到答复。有记录时两次各带一份历史，只有一个同 ID 的 `user/message`。
2. 原版 [notifySettlement 的前后顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1304-L1346) 是释放名额、尝试通知直属父级、发结束事件。通知之前会检查父级活跃状态。课程的 [Go](../go/cmd/dsh/sdk_spawn.go) 与 [TS](../ts/sdk.ts) 同样依赖父档的持久化输入。没有从独立子档推断一次新的派发。另 9 项竞争实验在旧写者还活着时先试抢锁，再在原写者退出后恢复。
3. [路径替换实验](../tests/sdk-lease.mjs)给 Go 临时构建加 `-overlay`，给两个 Node 子进程加 `--import`。只在打开指定测试锁文件后挪走它，保留各自的内核加锁、文件身份检查与 SDK 路由。三方各跑一项，覆盖连续换名两次、删除一次、连续换名三次，以及活写者竞争。打开次数分别为 3、2、3。第一个成功的恢复按[原版 Session 构造函数](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L424-L431)补一条 `session/end-seed`，没有重写旧记录。争抢失败没有追加。这里复核的是 macOS 常规文件，未推演任意文件系统。

### 哪些结果要分开解读

原版 [enqueueLive](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L278-L285) 会缓冲已发布的事件。曾观察到发送成功后马上停进程，子日志没有这条记录。保留这个差异，不能用增加等待时间把回执解释为持久化承诺。

原版 [子任务初始化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1026-L1040) 在派发时写入委派策略。原版安装相同的文件与控制插件时还公开 Bash。课程的项目文件和[多层委派](#从子任务派出下一层)分别授权，默认不给孩子 Bash。后续变更父级权限的传播、独立代理预设还不能据此判等。

进程退出前落过盘的可读前缀可以验证恢复。写入完成和结果持久化之间没有通用事务。模拟缺失后缀不代表操作系统总会恰好写下这种前缀。脚本模型主动发起后续读回，没有把这一动作当作真实模型的重试保证。

## 命令检查怎样影响工具和回合

[39–44 章](../book/39-verdict.md)使用 `sdk-minimal` 显式插入 `bash-local` 和 `hooks-claude-code`，不自动搜索或执行项目里的检查配置。命令配置可运行本机程序。只加载自己审阅过的命令，不能把模型返回的文本当作命令拼进去。测试使用回环 HTTP、临时目录和固定的本地脚本，没有请求真实模型。

| 从哪一步验证 | 原版 DSH 与 Go、TS 分别运行后看到什么 | 定位代码 |
| --- | --- | --- |
| 三个处理器给出冲突意见 | 同级拒绝原因按顺序合并，较弱的询问理由不进入反馈。结构化事件名不一致会丢弃该段，退出 2 用标准错误，普通非零退出不采纳其输出 | [39](../book/39-verdict.md) · [Go](../go/cmd/dsh/sdk_approval.go) · [TS](../ts/sdk-approval.ts) |
| 写前拒绝，写后拦截，写后取消 | 前置拒绝不进入文件工具，后置仍可检查拒绝结果。批准一次也要走后置检查。拦截保留已写文件和会话内观察，模型看到纠正文本，SDK 不再携带成功差异。检查程序确认文件已存在后关闭 SDK，重读 V4 只有一条 `ABORTED` 结果 | [40](../book/40-redact.md) · [Go 结算](../go/harness/runtime.go) · [TS 结算](../ts/runtime.ts) |
| 同一批三个读结果 | 包括一次读失败，先提交三个结果，再逐个排入提示。两个检查给同一个调用的提示属于一条消息的两个块。三种写者与三种接手者的九次组合能恢复已拦截的结果和提示，不重新执行检查，不能借用旧的文件观察 | [41](../book/41-hints.md) · [Go 收件箱](../go/cmd/dsh/sdk_directory.go) · [TS 收件箱](../ts/sdk.ts) |
| 启动，提交与切目录 | 启动提示、问题、运行环境和输入检查提示有固定次序。恢复只加入新启动提示。用两份标记文件把换目录固定在检查期间，快照已经是新目录，通知要等第二步 | [42](../book/42-propose.md) · [Go](../go/cmd/dsh/sdk_turn_hooks.go) · [TS](../ts/sdk.ts) |
| 第一条输入被拒绝，或有工具结果后才被拒绝 | 第一种没有开步和 HTTP 请求，第二种已提交的结果可以恢复。停止拒绝一次，下一步仍属同一回合。三端的六种不同实现交接均保留已接受输入，未接受的内容没有进入后续请求 | [43](../book/43-stopping.md) · [Go 的投影](../go/cmd/dsh/sdk_recover.go) · [TS 的投影](../ts/sdk-recover.ts) |
| 延迟子任务的启动提示 | 子程序进入模型后才放行启动处理器，收件箱实际出现提示再放行模型。父级没有收到这条提示。结束处理器看见子任务标识、类型和目录，其输出不会重新启动孩子 | [44](../book/44-residency.md) · [Go](../go/cmd/dsh/sdk_turn_hooks.go) · [TS](../ts/sdk.ts) |

在 `go` 目录执行 `go test -v -count=1 ./cmd/dsh -run '^TestReviewBoundary$'`，只用 Go、系统 Bash 和一份临时项目复现从写入到补充核对的三步。测试创建自己的已知配置，不依赖用户 HOME 中的文件。

在仓库根目录运行。第一组比较本仓库的独立实现。第二组再加入原版发行包与同版本的 Claude Code 命令 Hook 模块，两者均为 `0.2.3-alpha.3`。将示意路径替换为本机安装路径。标题出现 `Original` 才表示启动了原版程序。

```sh
npm run build
pattern='chapter 10 SDK (post |turn hooks |lifecycle |review )|chapter 5[34] (Go|TypeScript) applies'
node --test --test-name-pattern="$pattern" tests/contract.mjs

bin=/path/to/dsh/lib/bin.js
node_bin=/path/to/node
hook=/path/to/dsh-hooks-claude-code/lib/index.js
DSH_TEST_PROJECT_BIN="$bin" DSH_TEST_PROJECT_NODE="$node_bin" \
DSH_TEST_SUBAGENT_BIN="$bin" DSH_TEST_SUBAGENT_NODE="$node_bin" \
DSH_TEST_APPROVAL_HOOK="$hook" \
node --test --test-name-pattern="$pattern" tests/contract.mjs
```

[第 53、54 阶段](labs/sdk-parity.md#48-一次审批怎样放行工具)单独启用官方 Bash 审批测试。收到 `allowed-once` 只表示本次通过审批，文件版本、实际执行与结果处理仍可失败。

三处证据需要分开。结果写到一半失败时只发送已提交前缀的提示，由 Go 和 TS 的故障测试加原版源码确认。一直阻止停止时两端在第四次拒绝后报告 `round_limit`，原版要求处理器自行终止。旧孩子关闭后同名重开，Go 练习拒绝迟到的旧回调，三方进程只验证了活跃期间到达的启动提示。

## 项目说明怎样进入下一步

从 [45–50 章](../book/45-roots.md) 走一次查找、筛选、裁剪、交付和恢复。固定提交的 [agent-instructions](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src) 默认由 base 装配。对比实验给三个最小 SDK 加相同插件和临时目录。开始前可以在 `go` 目录单跑 `go test -v -count=1 ./cmd/dsh -run '^TestDeep50InstructionLifecycle$'`。

| 检查点 | 原版 DSH | Go、TS 与证据 |
| --- | --- | --- |
| 向上查根，向下合并 | `findProjectRoot`、`discoverInstructionFiles` | [Go](../go/internal/instructions/files.go) 与 [TS](../ts/instruction-files.ts) 验证常规文件标记、两处全局顺序、同组副本、不同位置同文、关闭标签转义和自定义候选 |
| 一份消息能放多少 | `renderInstructionChains`、`truncateToFit` | [Go](../go/internal/instructions/render.go) 与 [TS](../ts/instruction-text.ts) 检查 425 字节双预算合并后逐字等于 526 字节，摘要覆盖完整内容 |
| 何时发出 | `projectTouch`、`syncInbox`、`agent/pre-step` | [Go](../go/cmd/dsh/sdk_instructions.go) 与 [TS](../ts/sdk.ts) 验证首次提示顺序、失败读取、成功读写编辑、多目录批次、补丁未触发和下一步领取 |
| 旧版本能不能继续使用 | `visibleInstructionChanges`、`rollbackGroup`、`visibleBaselineSource` | [Go](../go/internal/instructions/compose.go) 与 [TS](../ts/sdk-instructions.ts) 核对整组回退、替换、撤销、空基线、手动压缩后的重建和 9 种跨进程交接 |

在仓库根运行。末条需要可运行的原版 `@deepseek-ai/dsh@0.2.3-alpha.3` 和匹配的 Node，替换为本地安装路径。仅给课程两端运行时可停在第三条。三方均只使用合成说明和回环 HTTP。

```sh
npm run build
pattern='chapter 10 SDK instructions '
node --test --test-name-pattern="$pattern" tests/contract.mjs
bin=/path/to/dsh/lib/bin.js
node_bin=/path/to/node
DSH_TEST_PROJECT_BIN="$bin" DSH_TEST_PROJECT_NODE="$node_bin" \
node --test --test-name-pattern="$pattern" tests/contract.mjs
```

核对输出中是否含 `Original`。[固定测试集](../tests/sdk-instructions.mjs)先跑八个行为场景各三端，再跑三乘三交接。这个数字不包括原版的嵌套工具、远端文件提供方、默认个人目录、所有并发插队和符号链接组合。课程的文件检查约束在选定的根与显式全局目录内，默认关闭。

## 技能目录和正文何时进入请求

[第 51–56 章](../book/51-front.md)沿着 `price` 走完发现、调用、修改和撤下。[固定脚本](../tests/sdk-skills.mjs)为每项实验分配独立工作目录和两处用户目录，实际启动 SDK 进程并检查回环 HTTP 请求与工具回执。模型只返回指定动作。

| 观察点 | 原版固定提交 | 课程实现与差别 |
| --- | --- | --- |
| 同名如何处理 | [discoverRoot](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L738-L764) 与 [collectLayer](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L570-L585) | [Go](../go/internal/skills/registry.go) 与 [TS](../ts/skill-files.ts) 测过目录型与文件型定义、项目遮盖、禁用默认根、自选根与随包根、无效文件、跳过 .system。限定在一个本地作用层 |
| 谁能打开正文 | [工具和预处理](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L141-L217) | 目录中不含正文。用户来源和模型入口分开校验，跨块去重、管理员排除、工具或钩子内容中的斜线、模型请求参数和错误均有断言。[Go](../go/internal/skills/tool.go) · [TS](../ts/sdk-skills.ts) |
| 文件改名 | [get](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L503-L521) | 关闭监听后先发旧目录，改文件名字段再请求旧名。旧名失败、新名成功。Go 初版少了一次索引失效，第二个请求仍失败，现已复测 |
| 清单可见性 | [catalogHistory](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L383-L400) | [Go](../go/cmd/dsh/sdk_skills.go) 和 [TS](../ts/sdk-compact.ts) 核对从有变空、目录不变、切工作目录、发现不完整与恢复、压缩遮蔽后的完整替换。跨进程不再重复旧的明确点名 |
| 写入与回执 | [fs/observed](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L143-L146) | 原版在写入时通知。两端起初等回执成功才清缓存，后置检查拦住回执后漏发目录。改为 [Go](../go/internal/project/mutation.go) 和 [TS](../ts/project-files.ts) 在直接写入成功处通知，核对 `HOOK_BLOCKED`、文件内容、新清单三个结果 |

在仓库根目录操作。前三行跑 Go 与 TS。若有本地固定发行包 `@deepseek-ai/dsh@0.2.3-alpha.3` 与配套 Node，填入实际安装路径再执行后半段，核对输出中确实有 `Original`。包含钩子的原版用例还需要匹配安装的 `@deepseek-ai/dsh-hooks-claude-code`。

```sh
npm run build
pattern='chapter 10 SDK skills '
node --test --test-name-pattern="$pattern" tests/contract.mjs

bin=/path/to/dsh/lib/bin.js
node_bin=/path/to/node
hook=/path/to/dsh-hooks-claude-code/lib/index.js
DSH_TEST_PROJECT_BIN="$bin" DSH_TEST_PROJECT_NODE="$node_bin" \
DSH_TEST_APPROVAL_HOOK="$hook" \
node --test --test-name-pattern="$pattern" tests/contract.mjs
```

启用三端和原版钩子后，15 个独立场景各跑三端，另有 9 种交接和 2 个课程专用工具限制实验，共 56 项。只跑课程两端时是 36 项。没有加载个人技能、远端提供者或动态作用层。

## 找出总价函数

先在 `go` 目录运行 `go test -v -count=1 ./cmd/dsh -run '^TestDeep62'`。启动的 Go 进程只知道工作目录，测试没有告诉它实现总价的文件名。查看 [第 57 章](../book/57-argv.md) 到 [第 62 章](../book/62-locate.md)，分开复原每一步。

| 走到哪里 | 原版 DSH 怎样做 | 在课程端看哪里 |
| --- | --- | --- |
| 选工具 | [buildGlobCommand](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L93-L120) 查文件路径，[buildGrepCommand](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L113-L119) 查内容。两种模式有各自的语法和默认遍历范围 | [Go](../go/internal/search/args.go) 和 [TS](../ts/sdk-search.ts) 都按参数单元传给本机程序 |
| 进程结束 | [runRipgrep](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L240-L259) 先分取消、信号、失败和原始输出丢失，再判断是否没有匹配 | [Go](../go/internal/search/process.go) 与 [TS](../ts/search-run.ts) 分别收完两个数据流 |
| 留给谁看 | [capMetaBytes](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L107-L117) 对卡片另设预算，搜索总数不丢 | [Go](../go/internal/search/render.go) 与 [TS](../ts/search-format.ts) 同时核对模型请求和 SDK 结构 |
| 准备写入 | [requirePresent](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L87-L96) 查调用者对目标的已读记录 | [三端测试](../tests/sdk-search.mjs) 先命中同一行，盲改被拒。切换目录并读取后只修改新目录下的同名文件 |

这组实验使用 [search 配置](../examples/search.patch.yml)，不启用大结果存储。三端每端 13 个场景，另有 9 种交叉恢复，课程端共有 6 项附加检查。全组 54 项中，涉及原版的 18 项要显式提供发行包。进程信号、模拟超时和课程的目录限制有独立检查，不据此推断原版也具备同一隔离策略。

### 可选的真实只读实验

先跑下方的可控实验。若已有本机 Magpie 的 Kimi K3.1 Pro 路由，且同意产生模型请求，再在仓库根目录用以下命令。参数依次为同版本官方 SDK 客户端目录、配套 Node 和原版入口。最后可追加 `Go`、`TypeScript` 或 `Original` 只选一端。每端预期四次 Messages 请求，真实响应不保证始终服从固定计划。

```sh
node tests/search-live.mjs /path/to/dsh-sdk-client /path/to/node /path/to/dsh/lib/bin.js
```

[检查程序](../tests/search-live.mjs) 只连接本机 `127.0.0.1:3425`，查询唯一匹配的模型，使用临时项目、独立 HOME 和合成代码。Magpie 会按本机配置调用模型。回环转发器先缓冲每次响应，只允许预定的 `glob → grep → read` 和最后一次直接回答，意外工具请求立即停止转发。不打印请求、模型原文或密钥。这里验证的是实际模型与工具链，首字节延时和按帧实时展示不在此实验内。本轮官方 SDK 驱动三端，各四次请求，均返回与原始加法相符的 `TOTAL=10`。写操作只在本组的受控用例中验证。

### 复跑确定性用例

在仓库根目录操作。前三行跑 Go 与 TS。若有本地固定发行包 `@deepseek-ai/dsh@0.2.3-alpha.3` 与配套 Node，填入实际安装路径再执行后半段，核对输出中确实有 `Original`。

```sh
npm run build
pattern='chapter 10 SDK search '
node --test --test-name-pattern="$pattern" tests/contract.mjs

bin=/path/to/dsh/lib/bin.js
node_bin=/path/to/node
DSH_TEST_PROJECT_BIN="$bin" DSH_TEST_PROJECT_NODE="$node_bin" \
node --test --test-name-pattern="$pattern" tests/contract.mjs
```

## 超长结果如何保存和回读

在 `go` 目录运行 `go test -count=1 -v ./cmd/dsh -run '^TestDeep68'`。模型发起检索，三条命中只返回一条。两次进程之间改写项目，再用相同的授权目录和会话恢复。读第 6 行仍能读到第三条，但重搜结果为零。[第 63 章](../book/63-locator.md)从写入位置开始，[第 68 章](../book/68-reopen.md)把五个请求连起来。每一步都可沿[原版片段](../book/reading.md)到固定提交。

| 刻意改变哪一个条件 | 原版发行包、课程 Go 和 TS 看哪个结果 | 实现从哪里进 |
| --- | --- | --- |
| 调低 `grepMaxMatches` 或 `globMaxResults` | 分页的搜索按所有命中保存，单行预览限制依然生效，路径按完整排序保存。后置拒绝不落盘 | [Go](../go/cmd/dsh/sdk_spill.go) · [TS](../ts/sdk-search.ts) |
| 调低 `maxInlineTokens` | 已接受的超额结果单独保存。首尾可见、只见提示、原文保留有不同条件。重复调用使用不同文件，读取不再转存 | [Go](../go/internal/spill/retain.go) · [TS](../ts/spill-policy.ts) |
| 进程之间更换实现 | 三个写端乘三个读端。读到原先的命中，存储缺失或不可写时不能凭空发布地址 | [Go](../go/internal/spill/store.go) · [TS](../ts/spill-store.ts) |
| 把图片的像素密度与文字备注分开 | 同一份带密度的 PNG 可以原样保留。改变预算，移走临时原图，恢复后 `read_image` 仍能把图交给模型 | [Go](../go/harness/images.go) · [TS](../ts/attachments.ts) |

[50 项同题和附加检查](../tests/sdk-spill.mjs)使用真实进程、文件与脚本模型。原版可清理以往的临时根目录，课程只清理显式授权的专用目录。只放行当前会话托管文件的跨项目读取。图片检查覆盖指定样本，不等于已复现每一种编码器、格式和平台。

在仓库根目录操作。前三行跑 Go 与 TS。若有本地固定发行包 `@deepseek-ai/dsh@0.2.3-alpha.3` 与配套 Node，填入实际安装路径再执行后半段，核对输出中确实有 `Original`。包含钩子的原版用例还需要匹配安装的 `@deepseek-ai/dsh-hooks-claude-code`。

```sh
npm run build
pattern='chapter 10 SDK spill '
node --test --test-name-pattern="$pattern" tests/contract.mjs

bin=/path/to/dsh/lib/bin.js
node_bin=/path/to/node
hook=/path/to/dsh-hooks-claude-code/lib/index.js
DSH_TEST_PROJECT_BIN="$bin" DSH_TEST_PROJECT_NODE="$node_bin" \
DSH_TEST_APPROVAL_HOOK="$hook" \
node --test --test-name-pattern="$pattern" tests/contract.mjs
```

## 一张清单和两种提醒

[课程示例](../examples/todo.patch.yml) 同时装入 `tool-todo` 与 `repeat-tool-reminder`。原版基础配置默认允许多个进行中的任务，清单提醒默认关闭。这里为了缩短实验，禁止同时进行两项工作、开启间隔为 2 的提醒，将重复阈值也设成 2 和 3，并排除记账动作。原版、Go、TS 使用同一份配置。[原版对照](../book/reading.md)可以逐步查看相同职责。

在 `go` 目录运行 `go test -count=1 -v ./cmd/dsh -run '^TestDeep74'`。开始写一份任务表，读两次同一个文件，回答完成本回合。关掉进程，重启后再读两次。把[七次模型请求](../book/74-twoclocks.md)里新增的内容和[独立三方验收](../tests/sdk-todo.mjs)分开核对。

| 到哪一步 | 看到的行为 | 回到哪里找原因 |
| --- | --- | --- |
| 提交整份任务清单 | 多个字段错误一起报告，重复、空白和并行限制在通过字段校验后检查。拒绝不写半张表，接受后即使后置拒绝回执，记录仍然存在 | [Go](../go/internal/progress/list.go) · [TS](../ts/sdk-todo.ts) |
| 第 4 份请求 | 两次相同的读取，回执之后紧跟重复提醒和任务提醒。两次请求顺序由先收取工具附带消息、再形成步骤快照决定 | [Go 收取](../go/harness/runtime.go) · [TS 收取](../ts/runtime.ts) |
| 第 6、7 份请求 | 新进程接手，任务先提醒，随后重复调用才提醒。上一个回合最后的文字回复已经推进一次任务计数 | [Go 任务计数](../go/internal/progress/schedule.go) · [Go 重复检测](../go/internal/progress/repeat.go) · [TS 重复检测](../ts/sdk-repetition.ts) |

[同题及附加检查](../tests/sdk-todo.mjs)共 56 项，含 9 种历史交接、压缩后复原、写后拦截、两种提醒同批到达和课程工具隐藏。两项实验显式设置 `DSH_MAX_ROUNDS=6`，用于检查五轮工具后送达的回复。其余仍用默认步数上限。脚本模型只核对请求和事件，不预测真实模型是否会采纳提醒。课程重放日志计算状态，不生成原版投影缓存文件，也没有还原完整的宿主任务面板。

在仓库根目录操作。前三行跑 Go 与 TS。若有本地固定发行包 `@deepseek-ai/dsh@0.2.3-alpha.3` 与配套 Node，填入实际安装路径再执行后半段，核对输出中确实有 `Original`。包含钩子的原版用例还需要匹配安装的 `@deepseek-ai/dsh-hooks-claude-code`。

```sh
npm run build
pattern='chapter 10 SDK todo '
node --test --test-name-pattern="$pattern" tests/contract.mjs

bin=/path/to/dsh/lib/bin.js
node_bin=/path/to/node
hook=/path/to/dsh-hooks-claude-code/lib/index.js
DSH_TEST_PROJECT_BIN="$bin" DSH_TEST_PROJECT_NODE="$node_bin" \
DSH_TEST_APPROVAL_HOOK="$hook" \
node --test --test-name-pattern="$pattern" tests/contract.mjs
```

## 验证记录

- 固定提交的 99 个文件里，主线、入门页和独立实战共 402 处引用，100 个小实验另有 112 处。合并完全相同的行范围后，阅读器附带 465 段原版源码。
- 原版快照测试和三端比较合计 12 个测试文件、236 项通过。这里计入了原版自身测试，不能把 236 当作三端行为等价的数量。
- 同字节 RPC、官方发行包初始化到关闭、官方 SDK 客户端驱动两端、官方发行包重新打开两端分支均做了独立验证。模型服务使用本地响应。通过 Magpie 的独立真实模型测试见[对齐账本](parity.md#go-实作主线的验证边界)。

## 共享任务板与并发认领

先在 [第 76 章](../book/76-claim.md) 区分“没读到最新版”和“知道最新版也没有写权限”。再把[第 80 章](../book/80-shared.md)的两次调用换成真的 SDK 子任务。使用前文同一固定发行包、Node 运行时和回环模型。从项目根运行。

```sh
npm run build
DSH_TEST_SUBAGENT_BIN=/path/to/dsh/lib/bin.js DSH_TEST_SUBAGENT_NODE=/path/to/node \
  node --test --test-name-pattern='chapter 10 SDK team ' tests/contract.mjs
```

[同一份实验](../tests/sdk-team.mjs)在原版、Go 和 TypeScript 上各运行 17 种场景，另外把每种实现写的任务板交给三种读者恢复，合计 60 项。去掉两个环境变量只跑课程两端。

| 怎样安排输入 | 必须观察到的事实 | 去哪里看执行顺序 |
| --- | --- | --- |
| 先拦住两位成员，等两份模型请求到齐才给出同一认领动作 | 只有一个成功，另一个收到过期。根日志只有一张第二版快照 | [原版事务](../book/80-shared.md)、[Go 根上的锁](../go/cmd/dsh/sdk_team.go)、[TS 根上的队列](../ts/sdk.ts) |
| 编排普通成员、组长和休眠成员操作一张卡 | 能改派给尚未唤醒的成员。成员不能冒充组长。任务版本只在成功时前进 | [原版动作](../book/76-claim.md)、[Go](../go/internal/team/action.go)、[TS](../ts/team-board.ts) |
| 完成前置卡，再读等待中的卡 | 后者版本不变，就绪状态与重叠提醒可以一起改变 | [原版视图](../book/78-scopes.md)、[Go](../go/internal/team/board.go)、[TS](../ts/team-board.ts) |
| 改变默认值，重开原根或从既有对话另开独立根 | 重开保留开关及版本。独立根没有旧团队权限，在线子任务则能更新当前根 | [原版投影](../book/75-teamflag.md)、[Go](../go/internal/team/projection.go)、[TS](../ts/team-board.ts) |

原版按根排队，事件可先进入内存再等待刷盘。课程在持久化成功后接纳任务快照。以上实验没有把注入磁盘故障时的两种可见性当成相同，也没有替换宿主动态开关。

## 一条命令只有一次启动

先做[第 81 章](../book/81-jobslot.md)的准入题，再让模型连续发出一次前台命令和一次主动读取。用前文固定的发行包和 Node，在仓库根运行

```sh
npm run build
DSH_TEST_PROJECT_BIN=/path/to/dsh/lib/bin.js DSH_TEST_PROJECT_NODE=/path/to/node \
  node --test --test-name-pattern='chapter 10 SDK jobs ' tests/contract.mjs
```

[三方实验](../tests/sdk-jobs.mjs)使用[同一组插件](../examples/jobs.patch.yml)和同一回环模型。每个场景在临时工作目录中执行，使用文件控制进程的继续时机。没有指定原版可执行文件时，只运行课程端组合。

| 怎样制造故障 | 原版与两端都要观察到什么 | 代码和手工推演 |
| --- | --- | --- |
| 占满一个会话唯一的名额，再请求后台和前台 | 后台拒绝，前台执行但到期停止，另一会话仍能登记 | [准入](../book/81-jobslot.md)、[Go](../go/internal/jobs/registry.go)、[TS](../ts/jobs.ts) |
| 到期移交后立刻请求停止 | 登记和结算各一条，前后合计只有一份已输出的前缀 | [移交](../book/82-handoff.md) |
| 先打印十字节，再隔开几次采样打印六字节 | 八字节预算只留下最后六字节，并报告缺失。完整流超出磁盘上限后路径撤回 | [内存和文件](../book/83-jobtail.md)、[Go](../go/internal/jobs/output.go)、[TS](../ts/jobs-output.ts) |
| 用 `/plan` 在工具等待期间插话，再放行原进程 | 状态先是 `running, user steered`，完成后仍能收到输出 | [增量读取](../book/84-jobcursor.md) |
| 让两条后台命令在空闲期间先后完成，只给一次唤醒额度 | 第一条进入下一回合，第二条保留到下一步。短正文只有整条消息装得下才直接交付 | [通知](../book/85-jobnotice.md) |
| 交付正文后正常退出，换一个实现恢复 | 同一模型请求中正文出现一次。列表为空，旧编号不可控制 | [交接](../book/86-jobreopen.md) |

原版的注册表也接受任意生产者和独立观察者。这里验证 POSIX 独立命令通过工具层交付的行为。课程端额外限制传给子进程的环境，未宣称复刻用户登录 shell。

## 预算谁来执行

在仓库根运行下列实验。只对照课程端时省略发行包的两个环境变量。`DSH_UPSTREAM` 指向包含固定提交的本地 Git 目录。

```sh
npm run build
DSH_TEST_PROJECT_BIN=/path/to/dsh/lib/bin.js DSH_TEST_PROJECT_NODE=/path/to/node \
  node --test --test-name-pattern='SDK deadline |drains a timed-out process' tests/contract.mjs
npm run compare:timers -- "$DSH_UPSTREAM"
(cd go && go test -race ./harness ./internal/timer -run '^TestDeep8[7-9]')
```

[同一份搜索实验](../tests/sdk-search.mjs)先只改工具声明，再装入[执行策略](../examples/timeout.patch.yml)。固定发行包、[Go](../go/harness/deadline.go)与 [TS](../ts/deadline.ts)在第二种装配中才返回 `TOOL_TIMEOUT`，下一步 `read` 仍然成功。故意把取消时间移到工具释放资源期间，用[第 87 章](../book/87-toolclock.md)复查最早原因。

[定时器实验](../tests/timer-fixture.mjs)将固定提交中的 TS 文件编译到内存并运行，给它可控时钟和 `effect`、`mixin` 两个作用域操作。对 TS 课程实现使用同样的输入。Go 用 `testing/synctest` 复现相同的等待和变更时刻，包括空闲三拍、两人排队、关闭和补发。这里执行了原版计时器的函数体，未启动完整插件宿主。

## 一次外部报价怎样进入会话

先做[响应归属](../book/90-rpcpair.md)，再依次做[分页](../book/91-mcpcursor.md)、[命名](../book/92-toolname.md)、[按需登记](../book/93-mcpload.md)。同一批请求看到固定清单。关心结果处理时，从[资源视图](../book/94-blobview.md)接着做[输出声明](../book/95-mcpschema.md)、[流式响应](../book/96-mcpstream.md)和[重连](../book/97-reconnect.md)。

仓库根目录运行以下命令。[报价服务](../examples/mcp-server.mjs)只提供固定的商品数据，[对照测试](../tests/sdk-mcp.mjs)启动真实子进程和临时 HTTP 服务，模型响应由脚本安排。

```sh
npm run build
node --test --test-name-pattern='SDK mcp ' tests/contract.mjs
```

要同时验证原版，给第二条命令的环境设置 `DSH_TEST_PROJECT_BIN` 为同版本原版 CLI 入口脚本，`DSH_TEST_PROJECT_NODE` 为相应的 Node 可执行文件。三端共 90 个用例，包含三种写入端与三种读取端的九种互开。检查 SDK 工具结果、下一步的模型请求、系统段落、服务实际执行次数和旧记录能否恢复。用例只使用合成输入，不需要模型凭据。

注意两个边界。第一，原版标准流会保留部分非凭据父环境，课程默认也隔离了模型服务地址。第二，原版将底层协商与分帧交给 MCP SDK。课程双端直接实现这些选定路径，没有移植完整 SDK、全部管理命令、交互授权或通用的程序化结果对象。

## 网页搜索与抓取的三方对照

从[选服务](../book/98-webroute.md)走到[算跳数](../book/99-webhop.md)、[读正文](../book/100-textcap.md)和[保留可见价签](../book/101-webvisible.md)。接着在[验证查询](../book/102-queries.md)、[交错合并](../book/103-rankmix.md)、[准备引用](../book/104-webquote.md)和[等待名额](../book/105-webslot.md)中增加独立搜索来源。源码索引见[第二十单元](../book/reading.md#二十给铅笔报价找网页证据)。

先在根目录构建。下面的第一组只需要本地 Go 与 TS，使用 [sdk-web.mjs](../tests/sdk-web.mjs) 的合成页面，不要求账号。可以只跑名称里含 `reopens V4` 的互开场景。

```sh
npm run build
node --test --test-name-pattern='SDK web ' tests/contract.mjs
```

接入 `0.2.3-alpha.3` 发行包时，将 `DSH_TEST_PROJECT_BIN` 设为发行包的 `lib/bin.js`，`DSH_TEST_PROJECT_NODE` 设为它使用的 Node 可执行文件。再运行同一条测试命令，包含九种互开在内共 81 项。模型请求只交给本机夹具。原版、Go 和 TS 通过各自的真实工具注册、调用、序列化和历史恢复路径。服务接口由回环 HTTP 模拟。

1. 看 `/redirect` 跳向 `/price`，再换成跨源地址。检查 GET 的次数和目标，网站端不应收到 API 身份或 Cookie。
2. 观察两个查询先后返回的差别。搜索结果的顺序仍然由查询下标和名次共同决定。一个查询出错时，确认另一个连接已关闭。
3. 检查下一次模型请求含有可引用的 URL，展示元数据保留摘录，超长摘要只在模型侧缩短。另开进程时先恢复页面结果再发一次查询，原页面只访问一次。

原版直接抓取允许模型提供任意通过 URL 校验的 HTTP(S) 首站，部分错误页也可作为正文返回。课程额外要求宿主授权源，隐藏错误正文，单独授权用户问题的外发。原版通过账号或 API 凭据候选解析服务身份。课程仅验证显式端点与环境变量引用。Go 的 HTML 转换覆盖示例语法，复杂页面难以保证逐字相同。这里没有测试真实计费、全部账号切换或所有浏览器可见性规则。

## 同一条提问怎样产生两种标题

从[第 106 章](../book/106-firstprompt.md)开始。最小 SDK 会生成本地标题，基础套件另有首条输入生成器，SDK 应用补丁默认关掉它。第一个实验不添加生成器，第二个显式添加[插件](../examples/title.patch.yml)。实验代码位于[标题契约](../tests/sdk-title.mjs)。

```sh
npm run build
node --test --test-name-pattern='SDK title ' tests/contract.mjs
```

默认是 Go 和 TS。在命令前把 `DSH_TEST_PROJECT_BIN` 与 `DSH_TEST_PROJECT_NODE` 设为固定发行包的 `lib/bin.js` 和配套 Node，得到三方 57 个用例。原版只关闭外发日志，模型是回环 HTTP 夹具。整个实验不用真实问题或个人凭据。

- 先看原生事件序号。第一条人类输入为 5，目录消息也有用户角色。两种标题的 `messageSeqs` 都是 `[5]`。辅助请求中的 JSON 也要是 5。检查恢复后的第二轮上下文，其中没有自动标题。
- 再把带引号、换行和中文的完整数组卡在输入上限，确认主模型与标题模型可以相同也可以不同。少一个字节时辅助请求记录和 HTTP 请求一起消失。输出超限或模型流含工具时，保留本地标题。
- 把标题响应扣住再发第二轮，独立验收两轮主回答。释放后，检查同一标题从回退到生成的两次追加。关机时仍未完成应取消。三种实现互开文件时不重发请求，不重复通知历史标题。

原版支持按修订号取消、用户固定标题、提供方替换。课程实现首条输入这一路径，原生会话内用单次选择、关机取消和提交前复查当前标题保护写入。

## 普通模型请求的两个附加字段

打开[第 110 章](../book/110-logscope.md)和[回环场景](../tests/sdk-delivery.mjs)。原版发行包在最小 SDK 中默认装入日志和清单。课程额外要求宿主按源授权，实验只允许临时回环模型。使用虚构的铅笔问题。无需配置自己的网关或允许外部站点。

```sh
npm run build
node --test --test-name-pattern='SDK delivery ' tests/contract.mjs
```

设置 `DSH_TEST_PROJECT_BIN` 与 `DSH_TEST_PROJECT_NODE` 指向固定发行包的 `lib/bin.js` 和对应 Node 后，以上命令含原版共 48 项。

1. 用 `uploads contiguous` 将每次请求中的事件逐条对照当时的原生事件流。停在最小预算时不能跨过过大的第一条，也不能产生确认。
2. 比较 400 与 200 后回答流错误。前者保留待发数据，后者已有接收依据。在 `overlapping first-prompt` 中刻意把标题响应放在下一轮之后，确认发送位置不会回退。
3. 分别重开三种实现的会话，检查创建时间不变，第一条待发事件正是上次回执。在清单实验中关闭标题和 MCP 资源，检查两者都不在包名列表。
4. 仅课程实现接受两个宿主授权变量。日志与清单独立，来源授权不能互相替代。原版识别运行中的 npm 包版本与预设组合，课程按已实现配置使用兼容接口名，未把它们宣称为本机安装版本。

## 从子任务派出下一层

从[第 114 章](../book/114-depth.md)开始，在[同一份合成模型](../tests/sdk-nested.mjs)下对照原版、[Go](../go/cmd/dsh/sdk_tree.go) 和 [TS](../ts/sdk-tree.ts)。先在仓库根运行以下命令。

```sh
npm run build
node --test --test-name-pattern='SDK nested ' tests/contract.mjs
```

本地只跑课程两端。将 `DSH_TEST_SUBAGENT_NODE` 和 `DSH_TEST_SUBAGENT_BIN` 分别指向兼容 Node 与固定发行包的 `lib/bin.js` 才加入原版。三端共 60 项。只用回环 HTTP，日志交付用例只允许这次测试自己的随机端口。

1. 启动和追问。`price` 和 `tax` 各有一个名为 `math` 的孩子。真实请求给出完整路径，父日志各存一个短名。普通 V4 的 3 × 3 次交接逐一核对原父子编号，压缩日志按三个方向组成一圈复测。
2. 失联和权限。用损坏中段、无效头和缺文件分别重开，保留另一条分支。父任务已离线时，根可以停止孙任务。检查底层 HTTP 连接关闭，不能只看工具回执。课程继续拒绝将根的 Bash 自动授予子级。
3. 分支和任务板。先让子级完成一个回合再分叉，在九种交接里读取上下文并验证目录没有继承。另让孙任务从根的共享任务板认领，重开后用原所有者完成。模型能读到的旧历史、运行权限、已确认日志位置分别投影。

## 找回被摘要遮住的报价

在 [第 120 章](../book/120-twosources.md)先执行 `go run ./cmd/query --demo`。接着从仓库根复跑。`session query ` 也会选中三个 SDK 子任务控制用例，验证缺少查询服务时的错误传播。

```sh
npm run build
node --test --test-name-pattern='session query ' tests/contract.mjs
```

默认只测课程两端。若要加入原版，在命令前设置 `DSH_TEST_QUERY_ROOT` 指向已安装固定发行包及配套依赖的 `node_modules`，`DSH_TEST_QUERY_NODE` 指向配套 Node。`DSH_TEST_SUBAGENT_NODE` 指向同一 Node，`DSH_TEST_SUBAGENT_BIN` 指向固定发行包的 `lib/bin.js`。[原版适配器](../tests/query-official.mjs)加载 Cordis、会话、投影、JSONL 持久层与 `dsh-session-query-sqlite`。它只翻译调用形状和异常编码，查询、索引、投影都执行原版服务本身。原版模块核对版本 `0.2.3-alpha.3`，实验需要带 SQLite 和 Zstandard 支持的 Node。

1. [三端夹具](../tests/session-query.mjs)先放六条记录。在物理目录能找到 0–5，当前屏幕只有 5、3。追踪 0 得到替换链 2、5，全文搜 blue 仍能找到第 0 行。
2. 让工具先后停在仅声明、已启动。观察错误码、引用、时间和关步顺序，验证读取前后的原档字节完全相同。再检查目录冲突与直接读取在线快照的分歧。
3. 让三种 SDK 各启动一次父子任务，只用回环模型。进程退出后让三个查询器分别查家谱、搜索孩子的回答、定位父任务的用户输入。普通与压缩两种格式共 18 种方向。
4. 开启磁盘索引，再搜索只在内存出现的词。它可以被搜到，但文件里不应出现这个词。两端课程实现还会交叉重开课程索引，检查更新与删除。原版索引没有拿来做格式互换。

在支持以上模块的环境，查询器本身 84 项加缺失服务的回归 3 项通过。原版使用自己的 SQL 排序和游标，课程采用内存排序与本实例绑定的校验值。十余条小记录无法代表大型档案的延迟或驻留内存。

## 同一单价与两个进程

[第 131–136 章](../book/131-shellscope.md)沿用一个单价。原版固定发行包为 `0.2.3-alpha.3`。在仓库根目录先构建，将 PowerShell 7 的 `pwsh` 加到命令搜索路径，再运行以下命令。需要加入原版时，预先将 `DSH_TEST_PROJECT_BIN` 指向该版本的 `lib/bin.js`，`DSH_TEST_PROJECT_NODE` 指向配套 Node。测试使用临时工作区和回环模型，无须真实模型凭据。

```sh
npm run build
DSH_TEST_PWSH=1 node --test --test-name-pattern='SDK PowerShell |SDK terminal privacy ' tests/contract.mjs
```

[共用夹具](../tests/sdk-pwsh.mjs)分别向三套 SDK 发原生工具调用。在 macOS 的 PowerShell 7.7.1 上每端通过 13 项。仅运行默认门禁时没有 `DSH_TEST_PWSH=1`，依赖真实解释器的用例会明确跳过。

1. 对照持久与独立工具的模型目录、参数、非空校验、缺失后端、指定的解释器不存在。区分工具名和实际执行程序名。
2. 在同一终端写入价格 7，跨调用加 2 得 9，保留引号与多行文本。`throw`、空输出和原生非零状态分别处理。检查归属变量是否设置，测试不回显具体值。
3. 让解释器返回 7，下一次不能复用旧价格。让一条命令静默 500 毫秒，核对计数器只增一次。另让持续输出进度的命令超时，交付部分正文并回到工作区。原版有时在中断后重画一行 `dsh> `，断言只允许这个已观察到的差异。
4. 独立进程分别检查环境、目录、标准错误和退出码，再发一个由工作区文件控制结束的后台任务。核对登记、列表、等待和唯一结算。
5. 仅课程端另测历史保护，每端 2 项。两种终端都在当前子进程关闭默认交互历史保存。这是课程的隐私选择。另有 1 项 TS 测试按 Windows 路径语法核对 7、带引号的绝对目录、5.1 的候选顺序。Go 在 `go test ./internal/pwsh` 中另验同一顺序。为避免在当前工作区误选同名程序，两端都跳过相对搜索目录。

原版还支持不同系统的进程检查和更灵活的插件装配。这里使用 macOS 的真解释器。没有用交叉编译结果代替 Windows 或 Linux 上的交互证据。

## 同一句反馈的两条路径

[第 139 章](../book/139-queryroute.md)先在 Go 中重现一次请求，再从[第 142 章](../book/142-cmdreceipt.md)看异步结束的条件。仓库根目录的重跑入口如下。

```sh
npm run build
node --test --test-name-pattern='SDK commands ' tests/contract.mjs
```

默认只运行课程代码。加入原版 SDK 时让 `DSH_TEST_PROJECT_BIN` 指向固定版 `lib/bin.js`，`DSH_TEST_PROJECT_NODE` 指向配套 Node。另设 `DSH_TEST_COMMAND_ROOT` 指向含 Cordis 及固定版组件的 `node_modules`，`DSH_TEST_COMMAND_NODE` 使用配套 Node。测试以临时目录作为工作区，模型只连接回环服务。

| 对照 | 原版证据 | Go 和 TS 如何复做 |
| --- | --- | --- |
| 原生命令 | [原版组件](../tests/commands-official.mjs)实际注册命令服务、压缩、目标、导出、反馈。空压缩后端和目标状态用替身，连接只登记路由。先验取消，再验实际作用域释放 | [共同场景](../tests/commands-scenario.mjs)逐项比目录、空白、未命中、附件拒绝、编号、参数、反馈表单与事件顺序 |
| SDK 输入 | [实际 SDK 查询](../tests/sdk-commands.mjs)只有四种内建形状可命中，权限缺参数和反馈进入模型通道 | [Go](../go/cmd/dsh/sdk_session.go) 和 [TS](../ts/sdk.ts)判断入口。失败命令不得再次提交为提示 |
| 图片与日志 | 课程控制器写日志，原版 SDK 重开后用普通消息继续 | 两种写入端分别交给三个读取端。请求正文不出现反馈文字，消息历史仍有先前的普通输入。另在两门语言里确认图片入会话与实际传图是两次判断 |

固定版组件的成功反馈回执含身份字段。适配器只在内存校验前缀后统一成简短回执，匿名身份没有落盘目录。课程直接输出简短回执。此差异不影响反馈正文仍在原始日志中。没有启动原版图形界面，也没有把课程控制器的三个方法宣称为 SDK 请求。

## 同一份会话的两种下载

[第 143 章](../book/143-viewblocks.md)开始把 `session-log-export` 分成面向阅读的正文和可还原事件的归档。原版 `formatSessionMarkdown` 选择标题与可见片段，`collectTurns` 用回合内的调用索引回填结果，`scanMarkdown` 识别代码。再看 `flushLiveSessionLog`、`serializeSessionLog` 和 `sessionLogZipEntries` 如何选择持久层数据与后代。最后用文件存储的校验失败观察归档中止。

在仓库根目录先 `npm run build`。设置 `DSH_TEST_QUERY_ROOT` 指向固定版原版依赖的 node_modules，`DSH_TEST_QUERY_NODE` 指向匹配的 Node，再给 `DSH_TEST_PROJECT_BIN` 与 `DSH_TEST_PROJECT_NODE` 指定同版本 SDK 入口和运行时。执行 `node --test --test-name-pattern='session export ' tests/contract.mjs`。[适配器](../tests/export-official.mjs)运行真实插件注册的下载处理器、JSONL、附件与 SQLite 服务。比较解压条目、解析后的事件和 Markdown 正文，避免把压缩时间戳和对象字段顺序当成恢复契约。

原版测试绑定本地合成数据。离线命令省去宿主的登录、网页按钮和实时投影。课程默认隐藏路径，只有明确要求时才比较路径段。Go 参数美化在深度大于 128 时回到原文。根目录约束、安全文件名和独占输出属于课程附加检查。

## 一次程序和两次读取

在 [Go 实验](../go/cmd/dsh/sdk_ptc_test.go)与[共同验收](../tests/sdk-ptc.mjs)里用单价 7 和数量 6。先从 [tool-registry-ptc](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src) 的 `PtcToolRegistry.getAll` 与 `declaredBindings` 解释两张表，再顺着 `jsonNormalizeArgs`、`commitHead`、`settle`、`renderRunOutput` 看调用如何穿过两层。[ptc-runtime-node](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src) 的 `scanProgram`、`currentValue` 和 `OutputLedger` 决定下一段程序还可以看到哪些名字、这一步还能输出多少内容。

最能分开几种状态的是同名变量。旧价 6，旧闭包返回这个价格。先抛错后声明，下一段打印 6 和 6。先声明 8 后抛错，下一段打印 8 和 6。清理进程并恢复 V4 后，上一轮变量不再可读，已经落盘的结果仍在。另用 48 字节的输出上限证明恢复器应能接收前缀与提示两块。逐行对照见[第 152 章起](../book/152-ptcroot.md)。

两端采用 QuickJS 的隔离环境，未模仿 Node 的环境继承、模块加载、进程调用与提权操作。持久脚本、复杂语法、跨批调度和图片分发限于已验路径，不能据此声称所有程序与原版等价。

## 一份订单如何分给两个子会话

原版 [workflow-ptc](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src) 先在 `start` 检查说明和脚本，在 `WorkflowExecution.agent` 验证选项后扣总额，再等并发名额。[tool-workflow](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src) 连接顶层事件、后台控制和预览。用[Go 实作](../go/cmd/dsh/sdk_workflow_test.go)中的两个同事追到 [structured.ts](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src)，分开看 `staged`、`pending` 和 `captured`。子工具成功而外层程序抛错，第一次的 7 不可提交。重试给 9，父程序只取到 9。

在根目录先运行 `npm run build`，再运行下列命令。需要复查原版时，按[原版 SDK 实验](labs/sdk-parity.md)设置 `DSH_TEST_PROJECT_BIN` 和 `DSH_TEST_PROJECT_NODE` 指向固定发行包入口与匹配的 Node。测试脚本创建隔离目录和回环服务，不使用真实订单。

```sh
node --test --test-name-pattern='SDK workflow ' tests/contract.mjs
```

[工作流对照](../tests/sdk-workflow.mjs)覆盖两种提交、队列、流水线、模型覆盖、回环子会话、取消、通知、嵌套和九种已完成会话的恢复。Go 和 TS 采用独立的 QuickJS 封装。对同步片段、结构深度、孤立代理项、未等待的子任务、宿主权限、输入交错与跨提供方的行为不作整体等价承诺。

## 同一条输出的两个窗口

原版 [jobs-local](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src) 的 `OutputRing.readFrom`、`LocalJobRegistry.readAt` 和 `readJob` 区分观察者与模型。初始记录 1 字节，随后加入 `价7`、`Q` 和 `A🍐BCDE`。末端 15，运行预算 8，结算预算 4。先等结算再查看会得到起点 7 的 `🍐BCDE`，模型首次领取后起点才变成 11。主动停止的原因是 `kill`，关闭服务是 `teardown`，外部观察表都需要跟上移除通知。

运行 `npm run build` 后，将 `DSH_TEST_JOBS_ROOT` 指向固定发行版装有原版组件的 `node_modules` 目录，`DSH_TEST_JOBS_NODE` 指向匹配的 Node。执行 `node --test --test-name-pattern='SDK job observer ' tests/contract.mjs`。原版驱动装载实际 Cordis、会话与作业注册表，工作生产者与活跃成员映射使用合成数据。Go 对照是 `cd go` 后的 `go test ./internal/jobs -run 'TestObserver'`。课程按显式范围过滤，未复刻原版所有 Cordis 挂载点。

## 存储服务的三方交接

[原版驱动](../tests/storage-original.mjs)装载固定版 Cordis、Storage、JsonStorageBackend、DomainFacility 和 defineDomain，价格约束由测试提供。原版和 TS 共用[十个场景](../tests/storage-scenario.mjs)，Go 在[存储测试](../go/internal/storage/storage_test.go)和[异常测试](../go/internal/storage/guards_test.go)中实做。`rollback` 用同名目录挡住第二次改名。`uncertain` 通过可控后端返回 `unknown-state`，没有把磁盘真的损坏。

在仓库根目录运行 `npm run build`，将 `DSH_TEST_STORAGE_ROOT` 指向固定版本组件所在的 `node_modules` 绝对目录，`DSH_TEST_STORAGE_NODE` 指向可加载它们的 Node。两项环境变量需传给以下两条命令。

```sh
node --test --test-name-pattern='SDK storage ' tests/contract.mjs
(cd go && go test -count=1 -race -v ./internal/storage)
```

[交接监督程序](../go/internal/storage/exchange_test.go)依次让三种实现各自写第一版，另一端用第二版读取 A 为 7、B 为 8，翻倍 A、删除 B 并更新全局值。最后由全新 Go 服务和直接文件解析共同确认 A 为 14、B 缺失、全局值为 4。整表到整表、分文件到分文件、整表到分文件各有九种顺序。只有跨布局引导时新全局槽从初始值开始。未设置原版路径时只运行本地实现，不将它记为三方验证。

## 检查点与原版互开

从[第 193 章](../book/193-rowstamp.md)开始。[组件驱动](../tests/projection-original.mjs) 在固定版 Cordis 中建立真实缓存与存储服务。先用[共同夹具](../tests/fixtures/checkpoint.json)对照身份、列表、前代标题、重放、内部坏值和冷读取回写。价格是实验注册的单元。再让[SDK 实验](../tests/sdk-projection-cache.mjs)对固定发行版、Go 和 TS 使用同一份补丁，改为 SDK 实际注册的 14 个单元。

先在根目录运行 `npm run build`。沿用[存储组件](#存储服务的三方交接)的 `DSH_TEST_STORAGE_ROOT` 和 `DSH_TEST_STORAGE_NODE`，另将 `DSH_TEST_PROJECT_BIN`、`DSH_TEST_PROJECT_NODE` 分别指向固定发行版入口和它的 Node。然后运行

```sh
node --test --test-name-pattern='SDK projection ' tests/contract.mjs
(cd go && go test -race -count=1 ./internal/projection)
```

两条组件用例分别驱动 TS 与原版。SDK 对照含三种写入方乘三种接手方，以及普通问答、读文件两种原版日志乘三种重建方。重建前只破坏临时目录里的缓存，再核对日志中新出现的普通重开标记并比较所有行的版本、序号与值。另测连续离线分支、目录切换、写入失败、缺字段、身份错误和内部类型错误等。关闭缓存仍能打开日志。原版的应答、日志可见和异步缓存落盘分开观察。仅启用课程本地实现时不会自动下载或宣称运行原版。

[Go 项目接线](../go/cmd/dsh/sdk_projection_cache.go) 和 [TS 时间线](../ts/sdk-timeline.ts) 维护的缓存可被原版读取。课程不会用一份列表缓存取代历史校验。完整图形客户端、全部注册单元的动态生命周期和所有旧版缓存的性能不在这组实验内。

## 模型凭据与授权流程

[原版驱动](../tests/auth-original.mjs)在固定版 Cordis 中装载 CredentialProvider、DeepSeekAuth 和 AuthorizationService。自定义内存存储、模拟账号与交互回调，不访问个人配置。[共同输入](../tests/fixtures/routes.json)喂给原版、[Go](../go/internal/credentials/router_test.go)和 [TS](../ts/deepseek-auth.ts)。29 个情形分别判断候选顺序、来源过滤、头类型和咨询次数。原版与 TS 的[流程实验](../tests/auth-scenario.mjs)还覆盖重复登记、拒绝、错误提交、三种取消方式、延迟回调和提交中的撤销。Go 在[并发测试](../go/internal/credentials/authorization_test.go)中用通道控制同一组时间次序。

先运行 `npm run build`，将 `DSH_TEST_AUTH_ROOT` 设为固定组件安装后的 `node_modules` 目录，`DSH_TEST_AUTH_NODE` 设为能加载这些组件的 Node。再沿用[原版 SDK 的路径](#检查点与原版互开)配置 `DSH_TEST_PROJECT_BIN` 和 `DSH_TEST_PROJECT_NODE`。在仓库根目录运行

```sh
node --test --test-name-pattern='SDK credential ' tests/contract.mjs
(cd go && go test -race ./internal/credentials)
```

[实际 SDK](../tests/sdk-auth.mjs) 把指定的合成值送往回环服务，以相等判断检验该头，再确认不会送入控制通道和普通会话文件。两端另外测试不在允许范围内的名字被拒绝，并在支持 Bash 的环境启动真实终端验证变量隔离。账号解析是测试替身，不能由此推出真实登录或付费服务已验证。

## 从浏览器回调到本地退出

[共用驱动](../tests/sdk-account.mjs)启动两个独立的本地服务，分别提供平台和通知接口。[原版一端](../tests/account-peer.mjs)实际挂载固定版本的 Cordis、WebServer、AuthorizationService 与 DeepSeekAccount。为避免写入个人配置，只替换存储为进程内的 CredentialProvider。TypeScript 走独立的 [账号服务](../ts/account.ts)。Go 编译 [测试进程](../go/internal/account/peer_test.go)，复用 [账号包](../go/internal/account/account.go) 的真实回调、网络请求和状态流。三端只返回布尔值或状态类别。

同一个[场景](../tests/account-scenario.mjs)同时核对错误来源、体积上限、重定向、平台拒绝、超期清理、初次与重复登录、PKCE 校验、重复字段、正在交换时重放、失败完成页、设备复用、资料缓存、小数文本、通知回报与过期订阅。退出时故意让余额迟到，第一次远端登出故意失败。再次登录后重放旧拒绝，新的授权仍然可用。

原版只把服务内部的原始平台访问数据交给宿主。课程进一步把向请求交付的能力封装在方法中，要求目标与登录仍然有效。相比原版可配置持久存储，课程只在进程内保留记录，设备信息里仅附操作系统类别，推理来源的明文传输只允许显式回环。这里的推理断言检查授权对象的去向及撤销，模型推理本身、个人网站和桌面嵌入需要分开验证。

## 由目录选择到账号推理

[第 231–248 章](../book/231-listingpath.md) 先读 [共用目录样例](../tests/fixtures/directory.json)，再走 [回环 SDK 实验](../tests/sdk-account-provider.mjs)。目录测试使用同一批顺序、重复、版本、隐藏项、标签和覆盖输入。原版与 TS 执行 [共用脚本](../tests/directory-scenario.mjs)，Go 使用 [同一张表](../go/internal/discovery/catalog_test.go) 及 [并发时钟测试](../go/internal/discovery/cache_test.go)。结果比对的是可见模型、请求解析、拒绝原因、有效字段和刷新时机。

[原版组件进程](../tests/provider-original.mjs) 载入固定版本的 Cordis、LlmRuntime、DeepSeekAuth 和账号提供方。授权来自内存替身，图片输入由固定的读取器提供，任务注册表以四个模拟任务验证退出的目标范围。实际网络只连接回环服务，检查目录、文件和消息三种请求。Go 与 TS 启动实际课程 SDK，使用 [同一份账号配置](../examples/account.patch.yml)。先用一张图多次发送检查上传复用，再用 404 检查内联回退。HTTP 与流内额度失败都不撤销登录。收到 401 后不应再产生推理请求。

原版直接投影输入的历史，课程 SDK 在四个进程中恢复同一会话来构造同样的增删序列。三端核对总价工具的延迟声明、历史引用和更新请求头，比较系统指令位于开头还是历史。课程另用双会话真实等待与 401 验证取消和保留收件箱。[浏览器授权](../go/internal/account/browser_test.go) 直接接入 Go 提供方，未调用个人账号服务。控制器的合并列表、初始化提前拒绝和宿主环境桥是课程设计。模型窗口与图片策略主要在初始化时绑定，尚未证明运行中更新所有能力、完整 CLI 或网页交互一致。

## 官方目录与有效请求

从[第 249 章](../book/249-catalogentry.md)开始。原版的 [API Key 提供方](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src)先解析协议，再决定是否跟随目录。替换表与内建表完全相同仍会跟随。对照[模型事实](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts)与[调用准备](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts)，检查模型专属长度、路线默认值和显式值三层。看 [Agent 循环](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts)的 `requestProposal` 如何删除旧默认项再准备调用。

在仓库根目录先运行 `npm run build`。将 `DSH_TEST_PROJECT_BIN` 和 `DSH_TEST_PROJECT_NODE` 分别指向固定原版的 CLI 入口和配套 Node，`DSH_TEST_AUTH_ROOT` 和 `DSH_TEST_AUTH_NODE` 指向同一版本组件所在的 `node_modules` 与加载组件的 Node。运行

```sh
node --test --test-name-pattern="SDK official catalog |SDK official credentials " tests/contract.mjs
```

[组件实验](../tests/official-provider-peer.mjs)对照[十一组输入](../tests/fixtures/official-models.json)，在独立子进程中拦截读取，不对外发送凭据。Go 将相同数据交给可替换的目录读取函数。[进程实验](../tests/sdk-official-provider.mjs)则真的启动三种 SDK，检查回环请求、头部、上下文、恢复和失败事件。九种写入读取组合让旧路线从 `low` 与 1024 改成 `max` 与 4096，窗口不变时不应多出上下文。省略原版路径时只运行课程两端。

课程没有把项目补丁当作任意凭据转发权限，配置中的模型引用需要宿主许可。原版可使用凭据服务，课程实验只使用合成环境。原版读取列表走模型服务，课程额外通过控制器显示当前授权路线的可用条目。

## 配置编辑与会话选模

[第 258–275 章](../book/258-patchorder.md) 分三条证据链。仓库根目录执行 `npm ci` 与 `npm run build`。需要接入原版时，把 `DSH_TEST_AUTH_ROOT` 指向固定版本组件所在的 `node_modules`，`DSH_TEST_AUTH_NODE` 指向配套的 Node。未提供时运行课程两端。

```sh
node --test --test-name-pattern='SDK profile editor |SDK model host ' tests/contract.mjs
```

1. [原版组件实验](../tests/profile-peer.mjs) 在临时目录构造一个本地部署包，由真正的 app-boot 加载 [配置编辑器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts) 和 [默认模型](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts)，用可控插件拒绝校验或启用。比较[合成用例](../tests/fixtures/profile-rows.json)、重开、排队失败恢复、注释、禁用行、层间冲突、锁与符号。课程编辑器不执行第三方插件。
2. [原版控制器实验](../tests/controller-original.mjs) 装配真实的 [SessionController](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/index.ts) 及命令服务，在上传与历史服务启动前停下。替代目录、凭据描述和代理依赖，检查登录选择顺序、失败分类、调用顺序与保存失败的警告。这里未启动网页应用或远程网关。
3. [课程进程契约](../tests/sdk-default-model.mjs) 在回环服务上检查在途切换、跨提供方请求、历史恢复、无回答时的摘要和重启。三方交接的是合成的配置文件。Go 和 TS 还会交接 V4 历史，区分会话与部署默认。原版 [preStep](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts)、[模型状态](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts) 和 [摘要路由](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts) 提供这些行为的源码依据。

## 表单为什么要回到写锁里查版本

从 [第 276 章](../book/276-livefields.md) 开始，先给主题色标记在线可改，让连接地址保持不可见。原版 `SettingsForms.describe` 先生成 `volatileForm`，再独立投影三层数据。`redactSecrets` 清除字段，`plainSchema` 继续处理模式里的默认样例。Go 的 [Form 与 RedactSecrets](../go/internal/settings/schema.go) 和 [TypeScript 对照](../ts/settings-schema.ts) 按同一夹具检查容器和联合分支。公开视图相同也不能推断配置未变化。

再复现一次外部写入。先描述版本 0，另一位编辑者把 4 改成 7。原版 `ConfigEditor.synchronize` 读入新补丁，`SettingsForms.write` 的回调才比较版本。[Go 的 write](../go/internal/settings/forms.go) 和 [TS 的 write](../ts/settings.ts) 也让编辑器先重读，拒绝旧的 9 分请求后应保留 7。最后到 [第 289 章](../book/289-formremote.md) 继续测真实会话。课程使用受限的普通数据模式，模式引用编号与对象枚举次序可以不同。原版加载器的 JavaScript 插值和任意运行时代码不在这个实验中。

## 从预设声明到重开的会话

1. 从 [entryListProblem](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/definition.ts#L18-L39) 看组行检查。再读 [mountPreset](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/mount.ts#L204-L216)，它把声明交给 Cordis 和隔离作用域，审计失败、等待和根服务外泄。[课程工厂](../go/internal/preset/host.go)只允许明示的模块收窄已有能力，未决条件阻止激活。
2. [retain 与 bind](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L259-L300) 处理并发替换、引用与归还。[composeFrom](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L324-L338) 为子代理保留父版本。课程使用 `Lease` 和一次性释放。目录删除与旧版本清理分别观察。
3. [select](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L361-L394) 按代理串行，先重组、通知再追加选择事件。课程先检查写入再交换绑定，未发送全局变更通知。重开时看 [presetForObservation](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/agent.ts#L484-L489) 与[课程回放](../book/305-presetresume.md)，选择投影和工具版本指针的寿命不同。
4. 原版 [readDocument](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L245-L257) 会给可信编辑端返回完整插件 YAML。课程本地扩展对外部读者额外执行[结构白名单](../book/302-presetview.md)，不能把这个摘要作为可写配置。

## 提到插件、申请构建与实际安装

从[提及语法](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/grammar.ts#L58-L103)到[引用展开](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L167-L221)，原版 DSH 先在用户正文里按包名去重，选中前八个，再取目录和实例信息。原版会向模型提供若干本机文件位置。课程只用工作区内标记及选定字段，[Go](../go/internal/plugin/reference.go)还在两次顺序读取之间检查取消，[TS](../ts/plugin-reference.ts)独立执行。

[来源](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L108-L159)和[软件源回退](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L54-L98)分别回答“能否恢复这个包”和“失败后能再问谁”。[原版更新前置条件](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L188-L205)先排除官方管理包、受保护包、缺少有效版本或不可还原的来源。参看 [Go 版本判断](../go/internal/plugin/versions.go)与 [TS 版本判断](../ts/plugin-versions.ts)。

[批准构建](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L63-L96)先保留已有决定，批准时再检查整批是否仍待定。课程的[文件写入](../go/internal/plugin/builds.go)还会在同一把写锁里重读和发布，新增名单在同一批内去重。可运行[三端实验](../tests/sdk-plugin.mjs)核对组件行为，实验使用指定原版包的内部入口。没有把这组证据计作原版整机安装或热加载。

## 插件开关与框架实际状态

[管理器列表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L490-L550)分别枚举实例和包。实例的可写地址要用合成配置、父容器与实际模块证明。对照 [Go](../go/internal/plugin/inventory.go) 及 [TS](../ts/plugin-inventory.ts)。[开关写入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L43-L76)通过移除候选行试算是否可以回到默认值。课程操作 YAML 节点以保留注释，避免在无变化时重写配置。

[原版兼容性](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L51-L101)优先使用引擎要求，无法满足才按精确版本查询例外。[例外写入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L113-L140)把读写放到同一文件锁内，新增须确认风险。参见 [Go](../go/internal/plugin/compatibility.go)、[TS](../ts/plugin-compatibility.ts) 与[共享数据](../tests/fixtures/compatibility.json)。

[原版操作结果](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1407-L1462)在发生故障时也比较变更前后文件。[第 333 章](../book/333-applychange.md)专门在写后制造失败。[第 337 章](../book/337-pluginround.md)使用课程 SDK 的显式入口与本机模型。对照原版前置步骤 [`installPluginReference`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L229-L238)，原版等待前序决策，课程只在本步收集新的用户文本。管理器原版实验覆盖组件本身，课程控制器的同名操作不能据此当作原版 SDK 的原生方法。

## 安装、应用和升级分别在哪一步结束

[原版检查与版本列表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L645-L742)查名称、包声明、版本排序与兼容性。[Go 查询](../go/internal/plugin/package_lookup.go)和 [TS 查询](../ts/plugin-package-lookup.ts)保留版本顺序、查询并发上限、来源及省略数。原版用 pnpm 作为子进程，课程用宿主选择的绝对路径启动，并过滤父环境和对外结果。

[原版进程操作](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L323-L380)先备份、预检，[落盘核验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L496-L565)在命令成功后检查实装版本、插件声明和内部模块。比较 [Go 文件核验](../go/internal/plugin/package_verify.go)与 [TS 文件核验](../ts/plugin-package-verify.ts)。课程把修复成功和失败的事实分为两种回执，错误正文留在进程内部，不保存完整运行日志。

[安装与取消](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1015-L1186)共享一次任务的结果。进入应用后不再接受取消。[Go 的短锁](../go/internal/plugin/package_control.go)串行化这一时点，[TS 的控制表](../ts/plugin-package-operations.ts)依赖同步阶段切换。原版[更新失败时的恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L827-L845)单独保留原请求及旧版重装结果。课程对这一分支注入重载故障，使用真实子进程做端到端的本地包操作。公网 Git 路由、远端凭据、完整模块热加载不在这组实验里。

## 从模型工具到插件实例

第 350–355 章从原版 [apply 与 execute](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L86-L160) 开始，跟一次 [approveEscalation](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/escalation.ts#L210-L262)，再读 [setPluginEnabled 与 setBundleEnabled](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L975-L998)。按 [Go 会话入口](../go/cmd/dsh/sdk_plugin_tool.go)、[TS 会话入口](../ts/sdk-plugin-tool.ts)、[共用断言](../tests/sdk-plugin-tool.mjs) 反查本次批准的编号、当前页可见字段和重启后的状态。原版能接收安装源与构建授权，本课程只向模型开放宿主事先准备好的离线归档。

## 一次配置刷新与一次源码替换

从[第 356 章](../book/356-stocklive.md)开始拿库存条目做实验。先按原版 [reload](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1395-L1405) 区分有无热更新服务，再读 [reconcileProfile](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L937-L997) 与 [应用层的失败判断](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L409-L428)。配置协调会尝试重组，失败后可以留下一个已配置、尚未运行的条目。课程在 [Go 管理器](../go/internal/plugin/hot.go)和 [TS 管理器](../ts/plugin-hot.ts)里验证同一现象。

改源码时另看 [partialReload](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L652-L755)。先把两份候选全导入，第二份导入失败时第一份旧实例没有停。若第二份在运行时失败，第一份新版已经上线，需要先撤下它，再恢复两份旧实现。按[第 371 章](../book/371-recoverbatch.md)核对 [Go 的恢复顺序](../go/internal/plugin/source_reload.go)和[原版实验](../tests/plugin-source-peer.mjs)。源码实验主动注入已变化文件集合，文件通知由独立用例验证，不能合并宣称原版对所有编辑器与平台均已端到端通过。

## 从命令行跑一次任务

[第 372 章](../book/372-oneshot.md) 从 `parseDshArgs` 进入 `headlessCommand`。原版 `resolveAgent` 先观察再加锁复查，课程在持有租约、回放写入前检查会话来源。`firstSeq` 区分历史和本轮，`streamReasoning` 处理实时片段，`projectJsonRun` 消费追加事件。对照 [Go](../go/cmd/dsh/headless.go)、[TS](../ts/headless.ts) 和[三端测试](../tests/cli-headless.mjs)。课程只组合已实现的配置，默认隔离存储，保留较严格的文件边界和启动错误过滤。

## 启动器如何证明配置来源

先做[店铺调价](labs/launcher.md)。在同一份输入里，命令行参数、文件路径、补丁目标、插件声明分别有不同的拥有者。原版的[逐步入口](../book/reading.md#四十六启动前查清配置来源)逐项绑定到固定提交。

| 原版调用 | 本轮 Go 与 TS 对照 | 读者应观察的故障 |
| --- | --- | --- |
| `parseDshArgs → resolveBoot → runCli` | [Go](../go/internal/launcher/args.go) 与 [TS](../ts/launcher-args.ts) 交还首个应用词及所有后缀 | 把任务里的导出开关提前拿走，会给任务返回一份配置 |
| `initializeProfileFromDefault → prepareProfile → loadProfileDirectory` | [Go](../go/internal/launcher/profile.go) 与 [TS](../ts/launcher-profile.ts) 先准备目录，发布失败后重新检查目标 | 如果已有并发胜者，课程保留备份且不覆盖新目录。原版在这个分支清理旧备份 |
| `collectConfigDumpLayers → renderConfigDump → groupedDump` | [Go](../go/internal/launcher/dump.go) 与 [TS](../ts/launcher-dump.ts) 复用补丁引擎的层末回调 | 原版重算每个前缀，课程保存每层快照，避免引用别名。仅键顺序改变、匿名子项生成 ID 等细节未保证相同 |
| `generateConfigSchema → collectConfigSchemas → buildConfigSchemaDocument` | [Go](../go/internal/launcher/schema.go) 与 [TS](../ts/launcher-schema.ts) 逐项建立定义和条件 | 原版通过可信模块和原生声明对象收集，课程以固定包名目录为界，不执行第三方声明，也不覆盖同名模块多种解析结果 |
| `runDumpConfigSchema` | [Go](../go/internal/launcher/launch.go) 与 [TS](../ts/launcher.ts) 分别交付 JSON、诊断与退出状态 | `headless` 投影有受限项，输出合法 JSON 后仍退出 1。查不到显式补丁时没有文档 |

`--dump-config` 不执行 `!!js`。课程额外遮蔽常见敏感字段。逐字段比较对固定合成数据成立，不能推出任意用户文件逐字节一致。真实模型权限和应用生命周期仍要沿实际运行路径验收。

## 管理插件时究竟改了哪一层

先做[库存插件实验](labs/plugin-command.md)。下面按实际的 IO 顺序读取，原版的逐步符号和固定提交见[第 406–417 章导读](../book/reading.md#四十七在启动前管理插件)。

| 观察点 | 原版 DSH | Go 与 TypeScript 的实现及证据 |
| --- | --- | --- |
| 命令行边界 | `parseDshArgs` 只为首词 plugin 注册管理子命令。`runCli` 取回退出码 | [Go](../go/internal/launcher/plugin.go) 和 [TS](../ts/launcher-args.ts) 都在第一个转交词停下。`why stock --help` 的帮助由包管理器解释 |
| 初始化和版本豁免 | `runPlugin` 先试 `versionCommand`。读取和修改都在清单锁内进行，写规则时另持兼容性文件锁 | [Go](../go/internal/launcher/plugin.go) 和 [TS](../ts/launcher-plugin.ts) 不调用应用启动器。首次管理自定义配置从 base 开始。实际三次导出验证放行前、允许后、撤销后的库存条目 |
| 预查与执行 | `namedSpecs` 找显式目标。`anchorPathSpec` 按调用目录固定相对地址。`runProfilePnpm` 对照安装前快照与新清单 | [Go](../go/internal/plugin/package_cli.go) 与 [TS](../ts/plugin-cli.ts) 保留参数边界和子进程失败码。`view` 查不到时允许进入下一步，再核对实际依赖及其成员。确定不兼容时，在修改前拒绝 |
| 找到哪一份包 | `resolveBundleDir` 先问安装位置再问配置位置，`bundleManifest` 之后才判断补丁 | 真实 pnpm 安装树中已有普通包 fresh，本地同名测试插件未被选中。两端支持可信的安装清单入口，另用合成树覆盖空目录、安装位置有包和配置位置有包三种情况 |
| 校验失败的恢复 | `runProfilePnpm` 在版本冲突后先还原清单和锁文件，再按旧锁是否存在重装。`reconcile` 的平台拒绝只否决变更后的插件顺序 | [三端进程对照](../tests/cli-plugin.mjs)核对旧文件字节、旧锁缺席、修复参数、安装目录、启用次序与退出状态。另让修复进程失败，要求提示依赖树未恢复 |

**语义差异**　原版 CLI 从安装自身推导包查找入口，可以继承调用者环境和标准输入，并在本机记录操作日志。课程挂载六份内置声明，额外安装清单由宿主显式提供。只在受限目录查清单，默认不把父进程的服务环境交给 pnpm，不交互读取输入，不保存完整子进程日志。原版汇总多项冲突，课程可在第一个确定的冲突处拒绝。管理器自身的超时、锁等待和进程组采用课程现有机制。课程不提供 Desktop 宿主特权。

**能证明的范围**　真实离线 pnpm 只用于无脚本本地压缩包的安装、选择、导出、卸载。版本预查、平台拒绝和二次修复失败用可控的本机子进程构造。加载补丁证明声明可用，任意代码执行、原生扩展、远程源和交互式凭据不在此结论内。

## 从包到工具的四份证据

从[第 418–425 章的源码导读](../book/reading.md#四十八把配置送进运行中的工具)沿 `prepareProfile → loadProfileDirectory → readProfilePatches → boot` 读到工具注册，再回到[可运行的价格实验](labs/tool-activation.md)。固定版本的 CLI 或 SDK、课程 Go、课程 TS 分别运行自己的进程。可复现输入见[启动契约](../tests/cli-bundle-boot.mjs)。

| 核对什么 | 原版 DSH | 课程与实际断言 |
| --- | --- | --- |
| 读入的配置 | 整个包读取成功才加入 `profile.layers`。启动使用第一次加载的 `initialProfile`，再取 home 和 argv 覆盖 | [Go](../go/internal/launcher/runtime.go)和 [TS](../ts/launcher-runtime.ts)对照只含内置层、保留所有有效层的两份树。测试交换包序、让目标名不符、破坏第二个文件、审批和撤销运行时版本。三次独立启动依次只开放 read、edit、read |
| 模型可用的工具 | `resolveConfig` 决定 `applyPatch`，`apply` 以配置和服务依赖注册文件工具 | [Go 文件开关](../go/cmd/dsh/sdk_files.go)与 [TS 加载器](../ts/sdk-model-catalog.ts)分别保留配置和禁用状态。真实 pnpm 离线安装后只看到 `read`，卸载恢复五项。单独启用回环包清单时，[清单测试](../tests/sdk-delivery.mjs)核对禁用的文件插件也从清单消失 |
| 执行与回传 | 原版根据根注册表和 `toolStep` 决定定义是否可用。`capturedDefinition` 在执行时复查定义身份 | [Go 注册表](../go/harness/tools.go)和 [TS 注册表](../ts/tools.ts)在缩小声明时也缩小查找表。禁用后模型仍发出 `write`，三端均得到错误回执和包含未知工具错误的第二次请求，未生成收据。最小 SDK 的另一次合法调用真实读到合成价格 |
| 文件归档 | 两个模板的 ID 分别为 `session-persistence-jsonl` 和 `sessions`，最终进入同一个持久化插件 | 课程匹配固定主目录引用，只将编码交给已有模块。三端按会话定位实际文件。单次任务的 `none` 得到 `session.v4.jsonl`，最小 SDK 的 `zstd` 得到 `session.v4.jsonl.zstd` |

**差异与限制**　原版组合完整的插件树，运行时可能加载和替换插件。课程只允许两种应用的[受控数据修改](protocol.md#从包层启动已实现的应用)。静态检查可以显示更多配置。第 425 章用指针模拟定义身份变化，真实黑盒测试覆盖启动后点名请求已禁用工具的路径。下一组另用正在运行的 MCP 服务验证更新时点、拒绝策略和入口提示。两组均不覆盖所有授权模式或其他写入入口。

## 同名工具在执行前后发生变化

先运行[打印实验](labs/live-tools.md)，再沿[第 426–432 章](../book/reading.md#四十九工具换了旧请求怎么办)阅读。同一服务、同名工具、相同参数和说明可以对应不同定义。判断要看原请求发出时握住的定义和执行前实际可用的定义。

| 观察位置 | 固定原版 | Go 与 TS 证据 |
| --- | --- | --- |
| 一次发布 | `syncTools` 生成新的定义。`ToolStep.capture` 和 `declares` 以具体对象记录和比对 | [Go](../go/internal/mcp/host.go)在 `server.tool` 捕获目录指针。[TS](../ts/mcp.ts)在 `tools` 里保留 `gen`。一个店铺重发不会撤销另一家店的旧请求 |
| 已经加载过的名字 | `publish` 检查每个作用域的名字，撤下注册时暂留选择，发布有效的新表后删除不再提供的名字 | [Go](../go/internal/mcp/host.go)和 [TS](../ts/mcp.ts)都在发布时清理选择。[双会话用例](../tests/sdk-mcp.mjs)重新加载时要求 `Loaded` |
| 等待模型和审批 | 根表 `get` 要求 `toolStep.declares`，`createExecution` 先取可见定义，`capturedDefinition` 在执行前重新取一次 | [Go](../go/harness/tools.go)和 [TS](../ts/tools.ts)先记住当时的资格，再在入口复查。换表时的旧操作没有打印，新请求拿到第 1 号标签 |
| 打印已开始 | `dispatchToolBody` 调用已捕获工具，`createSuccessResult` 使用本次输出规则 | [店铺](../examples/mcp-server.mjs)收到首笔调用后暂存回执并要求换表。观察者在模型请求里确认发布，随后发出第二笔调用。两端与原版都分别收到第 1、2 号 |
| 哪一次可以跳过策略 | `reject` 直接拒绝只供程序内部使用的名字。普通未知名字仍可被 `tools/pre-execute` 拒绝 | [程序入口断言](../tests/sdk-ptc.mjs)只让 `run_code` 可直接调用。同一策略同时匹配 `read` 和未注册名，只有后者进入策略。前者得到 `UNKNOWN_TOOL` 及入口提示 |

[来源索引](sources.md#工具目录更新与调用时点)给出固定发行包、Hook 和三端回归命令。课程依靠 MCP 服务每次完整发布都更换所有远端定义这一特点。原版还可以组合不同的根注册表、多级作用域和其他来源，课程没有验证这些组合下的全部并发时序。

## 从编辑器到应用宿主

沿同一家店把三处状态连起来，每一步都要重新取证。

| 输入 | 原版入口 | Go 与 TypeScript 的观测 |
| --- | --- | --- |
| 编辑器只允许写一次收据 | [第 433–442 章](../book/433-acphello.md)中握手、会话、权限与取消的固定源码 | [官方 ACP 客户端连接](labs/acp.md)，确认批准前文件不存在，批准后内容为 36 |
| 应用加载技能并交付文件 | [第 443–450 章](../book/443-appsection.md)中注册目录、时区、宿主查询与文件交付 | [实验步骤](labs/sdk-app.md)，同时核对模型请求、交付事件、附件与磁盘 |
| 多次停机后核价 | [固定时间工具](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/time/src)及[原版调度器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/schedule/src/runtime.ts#L232-L329) | [日程实验](labs/sdk-app.md#6到期提醒怎样进入会话)，比较最近到期时刻、下一次唤醒与收件箱回执 |

### 日程重启时的两种收据

[三端重开实验](labs/calendar.md#6提醒已送到下一分钟能再送吗)从同一到期点追到 V4 日志和下一次请求。先检查原版 [deliverDue](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/schedule/src/runtime.ts#L266-L282) 如何先过滤，再跟 [recoverOutstandingExecution](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/schedule/src/runtime.ts#L342-L379) 和 [remove](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L245-L250)。同一条消息可能对应多项任务。只要它还在队列，就得把这些任务一起挂到原会话的空闲信号上。

[Go](../go/cmd/dsh/sdk_schedule_recovery.go) 和 [TS](../ts/sdk.ts) 分别用通道和 Promise 表示这个信号。两端从宿主已加载的会话中查找收件箱，原版还能激活未载入的目标和查询归档状态。日志里的移出与重新入队依旧是两个动作。不据此推断它们之间停机也能自行恢复。缺少 `lastDelivery` 时，三端都观察到重复提醒。

### 主进程退出之后的清理

在 macOS 设好[原版项目入口](sources.md#工具目录更新与调用时点)的 `DSH_TEST_PROJECT_NODE` 和 `DSH_TEST_PROJECT_BIN`，从仓库根目录运行。仅用临时目录与合成数据。

```sh
npm run build
node --test --test-name-pattern='checks the process group after its leader exits|promotes an existing command once|disabling background keeps the deadline' tests/contract.mjs
```

1. 对照原版 [alive](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/spawn.ts#L222-L260) 与 [observeRangeExit](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/spawn.ts#L338-L358)。直接命令的完成和组内最后一个成员退出各有自己的观察点。
2. 在 [Go](../go/internal/jobs/process_unix.go) 与 [TS](../ts/jobs-groups.ts) 的实现上做[第 82 章](../book/82-handoff.md#第四步主-shell-已经退出谁负责最后一个子进程)的两种取消。子进程关闭输出管道后，主进程退出仍不能立刻强杀它。检查作业事件、真实子进程是否消失和临时文件，不能单看输出状态。
3. 三方各测配合清理、忽略普通停止、前台超时转后台、禁止转后台，共 12 项。课程在强停之后最多额外观察约一秒，探测出错也会停止给该编号发信号。原版还区分部分平台错误。本次只验证了 macOS 一般同组子进程，没有承诺清理自行切换进程组的程序。
