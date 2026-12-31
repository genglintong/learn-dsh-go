# 按我们写出的每一步，对照原版 DSH

从课程的 `report 3` 开始，沿一笔合成请求做对照。它先请求两个固定工具，再发第二次模型请求。开启会话和尝试日志之后，同一笔 run 还能从另一个进程读取。每一步先确定我们新增了哪个状态、它何时对下一步可见，再找原版承接同一动作的函数。原版基线为 `841f76d3c51966375ebed9b25512ebce4ac02079`。

## 复跑的方法

在课程根目录运行前，先取得原版 Git 对象。第一条对照直接把同一组字节送进课程 CLI 和原版 SDK 传输层。第二条从固定提交导出临时快照，运行原版已有测试，并用相同的合成 prompt 和回复对照两套 HTTP adapter。它准备独立 Node 24 / pnpm 11 和测试依赖，运行结束后清理本次临时目录。

```sh
git clone --filter=blob:none --no-checkout https://github.com/deepseek-ai/deepseek-harness.git ../original-dsh
npm run compare:rpc -- ../original-dsh
npm run compare:upstream -- ../original-dsh
```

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

## 04 schema 可见性怎样跟上当前能力

**我们。** 让 `status-only` 从模型 schema 去掉 `catalog_total`。再让脚本模型强行请求它，验证 dispatch 仍会拒绝。HTTP 请求和 handler 前的检查是两个接缝。 [第 031–040 课](lessons/04-composition.md)

**原版。** 从 sdk-minimal 的 Cordis 配置找一个工具及其上层服务。再跟进 agent 请求头，找它如何比较上次 header 与当前工具集合，并把工具的增加或移除写进相关历史。课程在 boot 注入集合，每次模型调用取当前可见定义。 [sdk-minimal 装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml) · [请求头与工具差异](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L645)

原版测试故意以 zulu、alpha、mike 的顺序注册，再断言 request header 和实际请求都采用规范排序。进一步可通过 `toolOrder` 指定顺序。课程列表依赖启动注册顺序。 [原版工具排序断言](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/tool-order.spec.ts#L74-L100)

## 05 Session 的可恢复性来自哪里

**我们。** Go 写入 `remember synthetic-order`，退出再用 TS 的 `recall` 读回。从已发布的 revision 重建 transcript。文件里的 events 描述过程，messages 参加下一次模型请求。 [第 041–050 课](lessons/05-session.md)

**原版。** SessionEvent 是上层统一约定，存储实现可以更换。模型能看见什么由会话 surface 和事件投影决定。课程的 App 直接收集成功记录的 messages。比较换一个存储后端时哪一层要变，哪一层仍能按同一事件顺序消费。 [原版 Session 类型](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts) · [原版 JSONL 承诺](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/README.md)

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

## 验证记录

- 课程总门禁通过 25 项检查，覆盖两种 CLI 的工具回环、提交竞争、断进程恢复及课程链接。
- 原版固定快照通过 145 个自身测试，覆盖 Agent loop、工具排序、Messages 流和 SDK 传输。另有 1 项三端 HTTP 对照通过。
- 同字节 RPC 对照和官方发行包端到端探针通过。模型响应均来自本地 fixture；真实 DeepSeek 账号未参与本次运行。
