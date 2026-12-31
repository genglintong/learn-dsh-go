# 消息与回合状态

[本单元与原版 DSH 的逐步对照](../original-dsh.md#02-跟第二次模型请求)

`lesson-01` 能回显 `report 3`，但它收到一条模型消息就结束。现在把同一笔输入改成两轮。脚本模型先声明要查目录状态、再算三件商品的总价。运行时为两个调用回填结果，脚本模型第二次作答。第 011–020 课负责消息和循环，第 021–030 课实现它们调用的工具。两个单元一起到达 `lesson-02`。

### 复现旧行为

如果已按课程目录创建 `../dsh-practice-tools`，直接进入该目录运行最后一行。首次练习从课程根目录运行整段。完成本单元后，留在这里继续第 03 单元。

```sh
git worktree add -b practice-tools ../dsh-practice-tools lesson-01
cd ../dsh-practice-tools
npm ci
npm run lesson -- 02
```

阶段 02 在第一笔请求就失败，实际文本为 `echo: report 3`，预期 `catalog:ok | total:21`。先用一个临时 `dispatch` 打通消息流。在 `go/harness/tools.go` 让 `func dispatch(call ToolCall) (string, Code)` 返回 `"tool_placeholder", ""`。在 `ts/tools.ts` 让 `dispatch(call: ToolCall)` 返回 `{text: 'tool_placeholder'}`，声明返回类型为 `{text: string; code?: string}`。这时八个事件齐全，最终文本为 `tool_placeholder | tool_placeholder`。第 03 单元把占位实现换成真实工具，届时同一个 `npm run lesson -- 02` 会通过。在原课程目录可用 `git diff lesson-01 lesson-02 -- go ts` 对照参考实现。

```sh
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node dist/ts/cli.js "$@"; }
```

每次改完执行 `npm run build`，下文默认两端都跑。文件链接指向课程当前版本。历史快照里的 `Run` 只接收 prompt 和轮次上限，后来再加入工具注册表和历史消息。 [Go runtime.go](../../go/harness/runtime.go) · [TS runtime.ts](../../ts/runtime.ts) · [Go CLI main.go](../../go/cmd/dsh/main.go) · [TS CLI cli.ts](../../ts/cli.ts)

### 在写循环前手推一次输入

用真正的工具结果手推。下面是 `report 3` 进入第二次 `Complete` 的完整消息数组。第一轮的输入只有数组里的第一项。通过临时 dispatch 时，最后两项的 `content` 都是 `tool_placeholder`。

```json
[
  {"role":"user","content":"report 3"},
  {"role":"assistant","content":"","tool_calls":[
    {"id":"call-1","type":"function","function":{"name":"catalog_status","arguments":"{}"}},
    {"id":"call-2","type":"function","function":{"name":"catalog_total","arguments":"{\"quantity\":3}"}}
  ]},
  {"role":"tool","tool_call_id":"call-1","content":"catalog:ok"},
  {"role":"tool","tool_call_id":"call-2","content":"total:21"}
]
```

第二次模型答复为 `{"role":"assistant","content":"catalog:ok | total:21"}`，在 `Run` 返回前追加。外部调用者收到这句文本和事件。消息数组留在运行时，后面才会成为会话状态。

### 先扩消息，再接循环

两端先扩充第 01 单元的 `Message`。助手使用可选的 `tool_calls` 数组，工具结果使用可选的 `tool_call_id`。Go 用 `ToolCalls []ToolCall` 和 `ToolCallID string` 搭配相应的 JSON 标签和 `omitempty`。TS 用 `tool_calls?: ToolCall[]` 和 `tool_call_id?: string`。在各自的工具文件定义调用信封，保留 `id`、`type` 和 `function`。其中 `function` 再含 `name` 和字符串 `arguments`。Go 用 `ToolFunction` 对应内部对象，TS 可直接嵌套类型。

将 `Run` 原先的一次完成替换成以下循环，给函数签名增加整数参数 `maxRounds` 或 `limit`。CLI 先传入 4，等第 017 课再接环境变量。片段从原有 prompt 校验之后开始，事件数组与 `emit` 按第 016 课的方式初始化。工具事件共有 `round`、`tool`、`callId`，结果额外带 `text` 和可选的 `code`。在 Go 的 `Event` 中为这些值保留 `omitempty`，TS 用可选属性声明它们。Go 的 `validCalls` 由第 028 课逐条补齐，开始可以先让它返回 true。

```go
messages := []Message{{Role: "user", Content: prompt}}
emit(Event{Type: "turn.started"})
for round := 1; round <= maxRounds; round++ {
    emit(Event{Type: "model.request", Round: round})
    answer, err := model.Complete(ctx, messages)
    if err != nil {
        return Result{}, err
    }
    messages = append(messages, answer)
    calls := answer.ToolCalls
    if len(calls) == 0 {
        emit(Event{Type: "turn.completed"})
        return Result{Text: answer.Content, Events: events}, nil
    }
    if round == maxRounds {
        return Result{}, Code("round_limit")
    }
    if !validCalls(calls) {
        return Result{}, Code("invalid_model_response")
    }
    for _, call := range calls {
        entry := Event{
            Type: "tool.request", Round: round,
            Tool: call.Function.Name, CallID: call.ID,
        }
        emit(entry)
        output, code := dispatch(call)
        entry.Type = "tool.result"
        entry.Text, entry.Code = output, code
        emit(entry)
        messages = append(messages, Message{Role: "tool", ToolCallID: call.ID, Content: output})
    }
}
return Result{}, Code("round_limit")
```

在 TS 的 `run` 中编排同样的顺序。保留第 01 单元的输入校验和异步模型接口。`validateCalls` 在第 028 课实现为检查失败就抛 `Failure` 的函数，占位阶段可以先跳过这一句。

```ts
const messages: Message[] = [{ role: 'user', content: prompt }];
emit({ type: 'turn.started' });
for (let round = 1; round <= limit; round++) {
  emit({ type: 'model.request', round });
  const answer = await model.complete(messages);
  messages.push(answer);
  const calls = answer.tool_calls ?? [];
  if (calls.length === 0) {
    emit({ type: 'turn.completed' });
    return { text: answer.content, events };
  }
  if (round === limit) throw new Failure('round_limit');
  validateCalls(calls);
  for (const call of calls) {
    const identity = { round, tool: call.function.name, callId: call.id };
    emit({ type: 'tool.request', ...identity });
    const outcome = dispatch(call);
    emit({ type: 'tool.result', ...identity, ...outcome });
    messages.push({ role: 'tool', tool_call_id: call.id, content: outcome.text });
  }
}
throw new Failure('round_limit');
```

脚本模型先实现两条分支。最后一条为 user、正文为 `report 3` 时返回上面带两个调用的助手消息。最后一条为 tool 时，从尾部收集连续的工具消息，按原序连接正文。其它输入继续回显。然后按第 017 和 019 课把预算与 `loop` 接上。工具参数、其它脚本输入和真正的 `dispatch` 在下一单元完善。

### 上游怎样安排消息写入和恢复

上游 `ReactLoopAgent.step` 先把助手内容和来源写入 Session，再提取其中的 `tool-call` block 并执行。工具可以返回附加上下文，也可以声明当前 turn 完成。课程保持助手先于结果的顺序，助手使用扁平的 `tool_calls`，工具回填后进入下一次模型调用。 [ReactLoopAgent.step 的助手写入与工具调度](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L547-L584)

课程的失败回合只从进程出口返回错误码。上游的 `ReactLoopAgent.turn` 在 step 失败后尝试补记尚未结算的工具结果，尝试退回 inbox 认领，再记录带终止原因的 `turn/end`。上游单个 step 内可以重试模型请求，因此其 step 序号也不能直接当成本课程的模型请求计数。 [ReactLoopAgent.turn 的工具结果恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L349-L375) · [ReactLoopAgent.turn 的认领归还和收尾](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L384-L413) · [ReactLoopAgent.step 的重试分支](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L522-L545) · [源码索引](../sources.md)

## 011 区分 turn 和 round

一条用户输入产生一个 turn，期间每调用一次模型才增加 round。工具执行发生在两次模型请求之间，沿用提出该工具调用的那一轮。

**动手**　在进入循环前发一个 `turn.started`，在每轮调用模型前发一个 `model.request`。接好占位 dispatch，运行 `run 'report 3'`。只数上述两类事件，再用 `run hello` 对照。

**验收**　两笔输入都只有一个 `turn.started`。`report 3` 的 `model.request` 有两条，round 为 1 和 2。`hello` 只有 round 1。

**对照原版 DSH**　找到 [`this.step`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L314-L357) 的两层计数。一个原版 step 内还可以重试，一轮模型请求只对应这里的一部分工作。 [Go 主线 04](../../book/04-loop.md)

**排查**　看到两次 turn.started，就检查第二次模型请求是否重新进入了处理用户输入的入口。

## 012 按角色维护消息表

一轮结束后只留下最新消息，模型就无法同时看到原始任务、自己提出的调用和调用结果。运行时为每个 turn 保存一个有序消息数组，每次 `Complete` 接收这个数组。

**动手**　在练习的脚本模型入口临时把消息角色和长度写到 stderr。对 `report 3` 检查两次调用的输入，核对后移除诊断并重建。只用合成输入做这个检查。

**验收**　第一次只含 `user`，第二次依次含 `user, assistant, tool, tool`。调用模型前的长度依次为 1、4。最后一条助手消息随后追加，进入第二轮请求时还没有它。

**对照原版 DSH**　[`deriveMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L778-L798) 从当前可见节点形成消息。课程在数组中直接追加，重放事件和构造模型输入在原版可以分开。 [Go 主线 02](../../book/02-history.md)

**排查**　第二轮只有三条消息时，先找助手声明。两条工具消息即使都有结果，也需要前面的声明来解释调用 ID。

## 013 先记录助手的调用声明

第二次请求里的工具结果要能向前找到一条助手声明。若先写结果再写助手，接口会收到悬空的 `tool_call_id`。脚本模型还会因最后看到的角色是 assistant，走到回显分支，给出误导性的成功结果。

**动手**　临时把 `messages = append(messages, answer)` 或 `messages.push(answer)` 移到调用批次处理完之后，用 `report 3` 重跑。用第 012 课的探针定位角色变化，再恢复正确次序。

**验收**　错序时第二次模型输入为 `user, tool, tool, assistant`，引用指向了后面的声明。此时教学脚本的末条助手正文为空，结果会成为 `echo: `。恢复后第二次输入以 tool 结尾。

**对照原版 DSH**　[`assistant/message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555-L569) 把助手声明写在筛选工具块之前。把两句交换，第二次请求将缺少结果引用的来源。 [Go 主线 04](../../book/04-loop.md)

**排查**　用一张箭头图从每个 tool_call_id 指向声明。任何向后指的箭头都说明消息写入顺序有误。

## 014 文本回复是结束条件

结束条件取决于有无调用。助手消息可以同时给出解释文本和调用，例如“正在查询”以及一条 `catalog_status`。如果按文本非空提前结束，用户就只会看到前导说明。

**动手**　保留脚本模型为 `report 3` 生成的两个调用，把同一条助手消息的 `content` 临时改成 `查询中`。运行一次后恢复。`hello` 作为无调用的对照。

**验收**　第一笔仍有两次模型请求，最终文本由后续助手给出。第二笔只调用一次模型，最终文本是 `echo: hello`。

**对照原版 DSH**　在 [`toolCalls.length`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L564-L581) 上方再看一次长度上限。普通文本早退之外，原版还有截断和工具主动结束的分支。 [Go 主线 04](../../book/04-loop.md)

**排查**　模型同时给正文和调用时，先查调用数组的长度。只检查正文非空会提前交付中间回答。

## 015 同一回合回填多个结果

本轮的一条助手声明可以包含一批调用。每个调用都有一个独立的 tool 消息，才能为下一轮保留两个可区分的结果。把两个结果合并成一个 tool 消息会遗失另一个 ID。

**动手**　在循环处理占位工具时，为每个结果单独追加消息。脚本模型得到工具结果后，从数组尾部向前走到第一条非 tool 消息，再取其后的完整段落。用 `report 3` 检查 `call-1` 和 `call-2` 各出现一次。

**验收**　第二轮读到两个 tool 消息，次序与调用声明一致。临时实现返回 `tool_placeholder | tool_placeholder`。只读最后一条消息时会立刻退化成一个 `tool_placeholder`。

**对照原版 DSH**　[`tool/result`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L252-L268) 保存工具结果并标记来源事件。按本课两个 ID 各画一条箭头，不能按函数名合并。 [Go 主线 12](../../book/12-batch.md)

**排查**　只剩第二个结果时，从末尾向前数连续的 tool 消息。到助手声明处停下，避免把上一轮的结果也拼进来。

## 016 序号和轮次是两种计数

发事件时用事件数组长度加一分配 `seq`。Go 写一个接收 `Event` 的局部函数，TS 让 `emit` 接收 `Omit<Event, 'seq'>`。这样即使以后插入观测点，轮次也只由模型循环控制。

**动手**　在两端的 `run 'report 3'` 输出中挑出工具事件，按 `seq, type, round, callId` 四列抄成表。再看 `seq=7` 对应的事件。

**验收**　工具事件为 `3 request 1 call-1`、`4 result 1 call-1`、`5 request 1 call-2`、`6 result 1 call-2`。第七项是 round 2 的 `model.request`，第八项是没有 round 的 `turn.completed`。

**对照原版 DSH**　[`step/start`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L343-L357) 记录位置，[`SessionSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts#L40-L45) 标识事件顺序。一个步骤内可以出现许多序号。 [Go 主线 08](../../book/08-trace.md)

**排查**　若第二个工具显示 round 2，检查轮次递增是否放进了工具循环。只有再次请求模型才应进入下一轮。

## 017 从配置读回合上限

CLI 负责读取环境变量，运行时只接受已验证的整数。未设置或显式空值使用 4。其它值先检查字符都是 ASCII 数字，再转换并限制在 1–20，避免 `Number("1.0")` 之类的宽松转换绕开十进制字符串约定。

**动手**　在 Go 写 `MaxRounds`，用 `strings.Trim(value, "0123456789")` 查是否还剩非法字符，再用 `strconv.Atoi` 转换。TS 用 `/^\d+$/` 配合数值边界。把解析结果传给 `Run` 或 `run`。比较 `DSH_MAX_ROUNDS=1 go_dsh run hello`、`DSH_MAX_ROUNDS=1 go_dsh run 'report 3'` 和 `DSH_MAX_ROUNDS=1.5 go_dsh run hello`，同样替换成 `ts_dsh` 执行。

**验收**　第一笔成功。第二笔以 `round_limit` 退出 1。第三笔在装配阶段报 `invalid_config`。试加 `DSH_MAX_ROUNDS=0` 和 `DSH_MAX_ROUNDS=21`，两端也都报 `invalid_config`。

**对照原版 DSH**　[`maxParallelToolCalls`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L567-L574) 限制同一批的并发量。它和本课限制总请求次数的预算是两个独立旋钮。 [Go 主线 04](../../book/04-loop.md)

**排查**　先用零和上限外的值试启动，再用合法的 1 发 report。前者定位配置解析，后者定位运行期预算。

## 018 最后一轮拒绝新的执行

一次工具调用只有在后续还有模型请求预算时才有机会被消费。最后一轮先判断是否还要调工具，再决定中止或完成。若先 dispatch 再检查预算，最终错误码可能一样，但工具已经执行。

**动手**　将占位 dispatch 暂时换成一触发就给出独特标记的实现，例如 Go 里 `panic("unexpected_dispatch")`，TS 里先写一行 `unexpected_dispatch` 到 stderr 再抛错。用 `DSH_MAX_ROUNDS=1` 跑 `report 3`，再用 2 跑一次，随后恢复占位实现。

**验收**　上限 1 时只有 `round_limit`，没有触发标记，stdout 为空。上限 2 时会出现标记，证明探针确实插在工具入口，前一笔有判别力。

**对照原版 DSH**　查 [`result.concluded`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L566-L581)，原版允许工具宣告回合结束。最后一轮不再执行工具是课程为保留解释机会作的决定。 [Go 主线 04](../../book/04-loop.md)

**排查**　若上限 1 仍出现工具标记，把预算判断移到首个有副作用的调用之前，再用上限 2 证明标记有效。

## 019 故意构造不会结束的模型

为了验证预算，脚本需要在最后一轮要求工具。参考快照的 `loop` 先返回一条状态调用，再在第一次看到工具结果时返回同样的调用。这个用例足以耗尽两轮预算。

**动手**　加一个分支，让用户消息 `loop` 生成 `catalog_status`。当消息尾部是工具结果且其调用声明的前一条消息正文为 `loop` 时，脚本再次生成同一调用。两端都用 `DSH_MAX_ROUNDS=2` 执行 `run loop`。将上限调到 3，再推导一次回填后的消息序列。

**验收**　两轮上限时退出 1，stderr 为 `round_limit`，stdout 为空。三轮上限时，第二条调用声明前面是上一轮的工具消息，条件失效，脚本正常收尾。真正一直请求工具的测试替身可以固定返回一条调用，不用读取消息。

**对照原版 DSH**　[`nextStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L376-L384) 连同待处理输入决定是否继续。把永远要求工具的脚本换进去，找出课程在哪个判断阻断循环。 [Go 主线 04](../../book/04-loop.md)

**排查**　把每轮脚本检查的那条消息角色写下来。第三轮能结束的原因藏在上一轮的 tool 消息里，不能据此推断所有模型都会停。

## 020 把事件转换成状态图

把实现写成四个转移有助于审查错误出口。模型有终答时结束。有调用且有剩余预算时回填。有调用且已到上限时失败。回填完成后，控制流回到模型请求。参数出错依然产生工具消息，因此沿回填这条路径走。

```mermaid
flowchart LR
    request[模型请求] -->|无工具调用| done[回合完成]
    request -->|有调用且预算充足| tools[执行并回填]
    request -->|有调用且到达上限| exhausted[round_limit]
    tools -->|结果或工具错误已入消息| request
```

**动手**　让占位 dispatch 临时对 `catalog_total` 返回正文与错误码 `invalid_arguments`，运行 `report 3`，在纸上标记从处理失败回到第二轮模型请求的边。对比 `DSH_MAX_ROUNDS=2 go_dsh run loop` 和 TS 对应命令。下一单元真实工具完成后，改用 `total bad` 复现第一条路径。

**验收**　第一笔出现在 `tool.result.code` 的 `invalid_arguments` 被当作一条工具回复，CLI 成功拿到第二轮终答。第二笔沿耗尽出口失败，CLI 没有任何 stdout 结果。

**对照原版 DSH**　用 [`Phase`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L50-L62) 里的 idle、running、maintenance 重画状态图。课程的事件图只有单次 run，看不到维护态。 [Go 主线 08](../../book/08-trace.md)

**排查**　区分两条边。工具参数错误仍有回填，轮次耗尽则直接到错误出口。画图时从能否再次调用模型来判断。

[上一单元 · 终端请求与最小模型](01-first-turn.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 工具的协议与执行](03-tools.md)
