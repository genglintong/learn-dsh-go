# 21 父会话空闲了，整棵任务树就结束了吗

上一章的 `Deliver` 预先知道两张回执。现在改用 [第 16 章写的 Go 客户端](16-sdk.md) 操作真正的 SDK 服务。父模型在运行中才决定把查价交给 `price`。你事先不知道会有几个子任务，也不能通过读一条最终回答判断它们是否全部结束。

**在本机阅读器里**，选“等待整棵任务树”，依次切换正常交付、缺少交付、说法矛盾、长度截断。先停在“第一次空闲”，最后回到代码验证。

先做个决定。终端里刚出现 `session.status = idle`，你准备关掉服务吗？如果回答是“再等一会儿”，请把“等到什么事件”写下来。

## 1　把子任务卡在父会话第一次空闲之后

在 `go` 目录生成这一章。先跑一个没有外部进程的反例，再跑整章。

```sh
go run ./cmd/learn 21
go test -v ./_work -run '^Test21EarlyIdle$'
go test -v ./_work -run '^Test21([^0-9]|$)'
```

[练习起点的生成位置](../go/internal/exercise/chapters.go)只看 `sessionId`。它数出了一个父回合，看到了空闲，却算出待交付为 0。打开 `_work/21_tree.go`，在 `Observe` 里暂时只记录方法名。不要打印原始帧。你会看见 `subagent.started`，为什么它没进计数？

在[测试](../go/learn/21_tree_test.go)中找到 `Test21SDKTree`。它构建 `cmd/dsh`，加载[三项插件的配置](../examples/spawn.patch.yml)，启动一个回环 HTTP 服务。只有收到第一次父会话空闲，测试才会关闭 `firstIdle`，允许子任务拿到 HTTP 响应。电脑再快也无法抢跑。这个先后关系只由实验强制，线上还可能是子任务先完成。

```text
Go 客户端                父会话 desk                    子会话 price
    prompt ──────────→  第一次请求，要求查价
    ←───────────────   started，记录父子关系 ────────→ 等待模拟后端
    wait ────────────→  第二次请求，只看见工具回执
    ←───────────────   idle，结束父回合 1                 │
    放行 HTTP ───────────────────────────────────────→ 查价结束
    ←───────────────   收到 finished 和交付消息 ←───────┘
                        第三次请求，读到查价结果
    ←───────────────   idle，结束父回合 2
    ←───────────────   wait 回复 {}
```

**把两个 API 分开读。** 原版 DSH 的高层 `HarnessSession.run` 在普通 prompt 分支检查 [`session.status`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/api.ts#L293-L301)，收到本次父会话的空闲通知便结束观察。原版服务端的 `session/wait` 还检查后代。本章使用后一个接口。需要后台工作全部结束的调用方应从提交之前开始订阅，等树稳定后再验收。

## 2　先看信封，再解事件内容

同一条连接会收到三种不同形状的通知。这里省略 JSON-RPC 外层和无关字段，给会话取了方便阅读的短名。

```json
{"parentSessionId":"desk","childSessionId":"price"}
{"sessionId":"desk","event":{"type":"request/header","data":{"reason":"initial"}}}
{"sessionId":"desk","event":{"type":"turn/end","data":{"reason":{"kind":"completed"}}}}
```

第一条来自原版 [`subagent.started`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L251-L259)。服务端从新会话的来源和父标识建立关系。这类通知没有顶层 `sessionId`。把 `if f.SessionID != p.Root` 放在函数第一行，会安静地丢掉启动和结束两类通知。

另两条都是 `session.event`。原版 [`request/header`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L652-L663) 把记下请求头的原因写成字符串。原版 [`validatedTurnEndReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/api.ts#L309-L318) 则读取一个有 `kind` 的对象。尝试把 `treeParams.Event.Data` 改为统一的结构体，让 `Reason` 固定为 `struct{ Kind string }`。你会在处理请求头时提前失败，根本走不到 `turn/end`。保留给定的 `json.RawMessage`，先判断 `f.Event.Type`，再做第二次解码。

```go
var end struct{ Reason struct{ Kind string } }
if json.Unmarshal(f.Event.Data, &end) != nil || end.Reason.Kind == "" {
    return ErrTreeMismatch
}
p.Turns++
p.Failed = p.Failed || end.Reason.Kind != "completed"
```

把这段放进 `turn/end` 分支。`turn/start` 让 `Idle` 变回假。父会话的 `session.status` 才能把它设为真。别把子会话自己的 `turn/end` 算进父回合数。上面最后一行保留已经发生的失败，后来的成功不能抹掉它。

## 3　按身份合并两个独立的事实

先改 `Observe` 的前半段。收到 `subagent.started` 和 `subagent.finished` 时只检查 `ParentSessionID` 是否为当前根。其他树的通知直接忽略。目标树内的空 ID、自己指向自己、重复启动和陌生的完成通知都返回 `ErrTreeMismatch`。

原版客户端先执行 [`recordSessionRelationship`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/client.ts#L518-L530)，再把通知分发给订阅者。原版 [`subscribeSessionTree`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/client.ts#L475-L486) 会沿已经认识的父子边判断归属。练习只有一层。先用一张表把每个孩子的两个事实分开存。

```go
child, known := p.children[id]
if method == "subagent.started" {
    if known {
        return ErrTreeMismatch
    }
    if p.children == nil {
        p.children = make(map[string]childProgress)
    }
    p.children[id] = childProgress{}
    return nil
}
```

读 nil map 是安全的，写入前必须分配。把下面两行分别实现，注意 `map[string]childProgress` 读出的结构体是副本，更新后还要写回 `p.children[id] = child`。

| 在哪收到 | 应该更新什么 | 原版怎样解释 |
| --- | --- | --- |
| `subagent.finished` | 以 `ChildSessionID` 为键，`terminal` 保存 `stopReason`。要求已启动、未结束、原因非空，状态是 `ok` 或 `error`。只要状态异常或原因并非 `completed` 就保留失败标记 | 原版 [`info.local`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L260-L277) 只报告本地子任务。[`lastAssistantMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/types.ts#L182-L197) 允许附上输出，存在文字仍可能因长度上限停止 |
| 父会话的 `user/message` | 只有 `source.kind == "subagent-settled"` 才读 `senderSessionId`。以它为键写 `notice`。拒绝缺原因、重复和未知发送者 | 原版 [`senderSessionId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L168-L175) 由运行时设置。模型自己说“我是 price”不能替代这个来源 |

现在反过来送一次消息。先把 `notice` 的原因填成 `completed`，稍后才收到 `finished`，原因却是 `max-tokens`。这时两个格子都填满了，`Pending()` 确实是 0，`AfterWait()` 依旧应该拒绝。再看两个原因都是 `max-tokens` 的情况，此时证据一致，工作未完成。

```sh
go test -v ./_work -run '^Test21(Attribution|Partial)$'
```

| 交付说明 | 子任务终点 | 等待回复后应当得到 |
| --- | --- | --- |
| 缺失 | completed | `ErrTreeIncomplete` |
| completed | max-tokens | `ErrTreeMismatch` |
| max-tokens | max-tokens | `ErrTreeFailed` |
| completed | completed | 父回合也正常结束且空闲时才成功 |

这份检查针对一次全新任务，题目要求至少一个子任务。没有发起任何委派的普通聊天也可以成功结束，不能套用这里的全部业务条件。

## 4　走一遍真实 Go 服务

```sh
go test -count=1 -v ./_work -run '^Test21SDKTree$'
```

以下两行来自本章回环实验。尝试在纸上分别写出四次 HTTP 请求的发起者。子请求与父会话拿回执后的第二次请求可能互换到达顺序。

```text
父会话首次空闲 · 父回合 1 · 待交付 1
树等待返回 · 父回合 2 · 待交付 0 · HTTP 请求 4
```

跟着一次实际执行去找代码。每次跳转只回答一件事。

| 决定 | Go 实现 | 原版和对应的 TypeScript 实现 |
| --- | --- | --- |
| 谁把工具放进请求 | [toolRegistry](../go/cmd/dsh/sdk_session.go) 只给启用了插件的 V4 父会话加入工具。子会话的工具表为空 | 原版 [`defineTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L215-L227) 注册工具与指导语。[课程 TS](../ts/sdk.ts) 通过 `sessionTools` 决定可见性 |
| 为什么两份日志不同 | [spawnChild](../go/cmd/dsh/sdk_spawn.go) 先独立写子档描述与输入，再把关联写进父档。子会话不复制父对话 | 原版 [`createAgentMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L63-L77) 把任务写成有来源的转交消息。[课程 TS](../ts/sdk-spawn.ts) 的 `childInput` 也只包含归属、任务和精简提示 |
| 结果交给谁 | [finishChild](../go/cmd/dsh/sdk_spawn.go) 在父锁下为交付排队，唤醒父循环后才释放最后一个子任务的等待者 | 原版 [`notifySettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1324-L1340) 在空闲时排队，繁忙时还可以引导正在进行的回合。课程两端统一在新回合读取 |
| 为什么恢复旧记录还要识别插件 | [系统片段顺序表](../go/cmd/dsh/sdk_system_prompt.go) 接受 `tool:subagent`，验证顺序和内容索引 | 原版 [`TOOL_SUBAGENT`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/index.ts#L213-L220) 是 2800。[课程 TS](../ts/sdk-system-prompt.ts) 也保留这一顺序。两端的提示正文说明课程能力范围 |

我们实际碰到过一次单向故障。官方程序能读课程写的父日志，课程却把官方父日志判为损坏。定位到 `system/message`，才发现工具已经注册，系统提示的白名单却没跟上。补上具体片段后，原版、Go、TS 六个方向都能恢复父会话，重试已用的名字不会再次启动。不能靠跳过整类系统消息修这个错误。

### 排障实验　只换了目录名，子任务怎么没了

如果你看见“父回合 1，待交付 0”，先别改 `wait`。有两种解释。可能是你的计数器漏记了孩子，也可能是这次从没启动过孩子。用哪一条观测把两种解释分开？

先确保上面的四次请求通过。打开自己生成的 `_work/21_tree_test.go`，找到 `workspace`。目录名和调用 ID 都叫 `call-price`。在 `Test21SDKTree` 的 `for _, block := range latest.Content` **前面**临时插入下面五行，模拟一次错误的测试判断。

```go
wire, _ := json.Marshal(latest.Content)
if strings.Contains(string(wire), "call-price") {
    reply21(w, "pending")
    return
}
```

再跑一遍 `go test -count=1 -v ./_work -run '^Test21SDKTree$'`。这次第一条父请求直接拿到文本回复，模型没有发出 `tool_use`。没有子任务可等，延长等待也不会增加一次请求。

| 观测位置 | 插入五行后 | 删除五行后 |
| --- | --- | --- |
| 父会话首次空闲 | 1 个父回合，0 个待交付 | 1 个父回合，1 个待交付 |
| 等待返回 | 1 次 HTTP 请求，断言失败 | 4 次 HTTP 请求，2 个父回合，待交付归零 |

为什么只看最后一个 `user` 仍然会错？跟着两个原版位置逐一查。

1. 原版的 [`runtime-context`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L443-L457) 也会成为 `user/message`。Go 的 [sdkDirectoryContext](../go/cmd/dsh/sdk_directory.go) 把工作目录写成提醒。第一次请求的文本里已经能搜到 `call-price`。
2. 原版序列化时用 [`tool_use_id`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L117-L145) 从待匹配集合里取出调用。Go [messagesHistory](../go/harness/messages.go) 和 TS [serializeHistory](../ts/messages.ts) 都把结果放进 `user` 角色下的 `tool_result` 块。只有对上块类型和 ID 才能认领这张回执。看到上轮的 `tool_use.id` 也只证明模型发起过调用。

**删掉临时插入的五行**，保留这个容易撞名的目录，再跑一次。若这次能看到四次请求，却在第一次空闲时数出 0，接下来才去查 `Observe` 有没有处理 `subagent.started`。这个实验只比较固定脚本中的请求数。面对会重试的真实模型，要直接查启动事件与交付来源。

[双端测试](../tests/contract.mjs)里搜 `delivers B before A`。同样的判断失误会让模拟模型在第一轮等 B 结束，B 却要等模型先发出委派才会启动。现在先看到两张真实回执才放行 B，父会话读到 B 的交付后再放行 A。这个顺序由测试安排，线上没有 B 一定先到的保证。

## 进阶实作　让等待跨过下一次唤醒

现在换到服务端。保留应用其他部分不动，只替换 [sdkSession.wait](../go/cmd/dsh/sdk_session.go)。[进阶测试](../go/cmd/dsh/deep21_test.go)用 `testing/synctest` 把几个交接动作分开。

```sh
go run ./cmd/learn -deep 21
go test -overlay=./_deep21/overlay.json -v ./cmd/dsh -run '^TestDeep21([^0-9]|$)'
```

打开 `_deep21/sdk_session.go`。起点只读一次父回合的 `s.idle`，第一次通道关闭就返回。看表中第 2 行，你会在这里错过子任务。再试试只补一次 `<-s.children.idle`。第 3 行会让你第二次提前返回。别对可能为 nil 的通道直接接收。

| 持锁观察的时刻 | `s.idle` | `s.children.idle` | `s.maintenance` | 等待者应该怎么做 |
| --- | --- | --- | --- | --- |
| 1　第一轮开始 | A | 空 | 空 | 解锁，等 A |
| 2　父回合结束 | 空 | B | 空 | 解锁，等 B |
| 3　子任务交付 | C | 空 | 空 | 解锁，等 C |
| 4　压缩开始 | 空 | 空 | D | 解锁，等 D |
| 5　写入失败 | 空 | 空 | 空 | 返回最新的提交错误 |

A、C 属于两次不同的运行，共用同一个字段。通道关闭只说明旧的那一次结束。你要在循环中持锁复制当前的通道和 `s.failure`，然后释放锁。优先取当前运行，其次维护，最后检查子任务。三者都没有才返回。否则在 `select` 里等通道关闭或 `ctx.Done()`，醒来后重新观察。

为什么不能持锁等待？交付者正需要同一把锁，才能把通知放进队列并关闭 B。为什么等待者取消不能关闭 B？B 属于执行者，另一个客户端仍可能在等。完成后用 `go test -race -overlay=./_deep21/overlay.json ./cmd/dsh -run '^TestDeep21([^0-9]|$)'` 复查。

对照原版 DSH 的两层循环。内层 [`waitForTreeWork`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L273-L302) 追踪正在创建、执行与退出的后代。外层 [`idleSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L475-L491) 先记下父会话序号，等后代后再确认没有新工作，父级仍空闲且序号未变。Go 课程端在同一把锁下交接两组通道，TS 的 `Session.wait` 重新读取当前 Promise 集合。三者的共同点是**被唤醒后重新检查结束条件**。

## 做完之后还能推翻什么

只改[真实进程实验](../go/learn/21_tree_test.go)中的子任务，令流以 `max_tokens` 结束。保留子任务写出的文字，预测哪一个 HTTP 计数会变。答案是四次请求仍然全部发生，`AfterWait` 要返回 `ErrTreeFailed`。在测试副本里给 `reply21` 加一个条件，让传入 `checked-price` 时 `stop = "max_tokens"`，再把最后的期望改为 `errors.Is(p.AfterWait(), ErrTreeFailed)`。

[三方测试](../tests/contract.mjs)用同一条受控路径检查正常结束和输出截断。[官方客户端实验](../tests/sdk-client-parity.mjs)另起一个不相干的根会话，验证订阅不会混入它的消息。本章先做一层本地委派，持久化身份和会话记录。[第 114 章](114-depth.md)再让孩子继续派活。不能从这些实验推出恢复任意进行中的子任务、跨机器交付或完整的双向通信。

[参考实现](../go/learn/21_tree.go) · [测试](../go/learn/21_tree_test.go) · [协议与边界](../docs/protocol.md#在-sdk-里等待父子会话)

[20 谁来接住先到的子任务结果](20-delivery.md) ← [全书目录](README.md) → [22 名字还在，为什么可以再派一个孩子](22-roster.md) · [SDK 进阶实验](../docs/labs/sdk-parity.md)
