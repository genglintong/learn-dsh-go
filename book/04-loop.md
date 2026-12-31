# 04 两次请求，五条消息，一个回合

把第 2 章最后的限制找出来。`len(reply.Calls) > 0` 时，`Chat` 会拒绝提交。现在模型给出两个请求，先检查目录，再算三件总价。我们已经会执行这两个函数了。一个看似简单的改法是遍历请求，每算完一个就去问模型。先别写代码，第二个请求的结果何时能进历史？

## 1　画出第二次请求

在 `go` 目录生成本章文件。先看 `_work/04_loop.go`，再打开 `04_loop_test.go` 里的 `report`。它按输入扮演模型，最后一条是用户消息就发出两个调用，否则检查第二次请求的结构。这里没有大模型的随机性。

```sh
go run ./cmd/learn 04
go test -v ./_work -run '^Test04'
```

起点只问一次模型，连工具都没进。先看第一条失败，`第 1 章的输入检查丢了`。我们给新函数起名叫 `Loop`，之前写在 `Chat` 入口的检查不会自动跟过来。先把这三行放到 `Loop` 函数体的最前面，其余代码不动。

```go
if err := checkPrompt(ctx, prompt); err != nil {
    return history, err
}
```

重跑 `go test -v ./_work -run '^Test04'`。这次会看到 `工具应执行 0 次，实际 0`。次数都对，为什么还报错？

回到测试的 `if !errors.Is(err, ErrBudget) || n != 0`。左边检查程序有没有明确告诉调用方“没有下一次请求了”，右边检查是否阻止了工具执行。起点交出一条要求调工具的助手消息和 `nil` 错误，调用方会把半成品当成答案。同一测试接着传入预算 2。先画出第二次请求需要什么。

![report 3 的一次回合，第一次请求携带一条消息，第二次携带四条](assets/loop.svg)

用一张表自己重建。**每一行表示往消息切片追加了什么。** 模型请求本身不占位置。

| 新长度 | 追加的角色 | 内容或关联 | 下一步谁动手 |
| --- | --- | --- | --- |
| 1 | user | `report 3` | 模型读取 1 条 |
| 2 | assistant | 一条消息中有 `call-1`、`call-2` | 宿主先检查整批 |
| 3 | tool | `call-1 → catalog:ok` | 宿主继续执行 |
| 4 | tool | `call-2 → total:21` | 模型读取 4 条 |
| 5 | assistant | `catalog:ok \| total:21` | 交还调用方 |

一次用户请求到最终交付叫一个回合（turn）。这个教学循环里每请求一次模型算一轮（round）。一条助手消息可以要求做几件事。现在能解释为什么这里是 **1 个回合、2 次模型请求、2 次工具执行、5 条消息** 了吗？

## 2　先让没有工具的分支可以退出

把 `"slices"` 加回 import，复用第 2 章克隆历史的办法。用户消息只追加一次，放在 `for` 之前。用下面的骨架替换整个函数体，最上面的检查只保留一份。

```go
if err := checkPrompt(ctx, prompt); err != nil {
    return history, err
}
messages := append(slices.Clone(history), Message{Role: "user", Text: prompt})
for round := 1; round <= limit; round++ {
    if err := ctx.Err(); err != nil {
        return history, err
    }
    reply, err := model.Complete(ctx, messages)
    if err != nil {
        return history, err
    }
    if reply.Role != "assistant" {
        return history, ErrReply
    }
    messages = append(messages, reply)
    if len(reply.Calls) == 0 {
        return messages, nil
    }
    if round == limit {
        return history, ErrBudget
    }
    // 下一步填这里
}
return history, ErrBudget
```

仍用 `go test -v ./_work -run '^Test04'` 运行这一版。预算为 1 的分支已经符合约定。预算为 2 时会出现 `second request must include assistant calls and both matching results`。`report` 第二次看到的末尾是助手消息，缺了表里的第 3 和第 4 条。下一步就补这两条。

## 3　先检查整批，再逐个回填

把下面两个循环放到 `// 下一步填这里` 的位置。先假设第二个 ID 和第一个相同。边检查边执行会让第一个动作已经发生，才发现整批无法配对。如果第一个动作是写文件，返回旧历史也撤销不了它。

```go
seen := make(map[string]bool)
for _, c := range reply.Calls {
    if c.ID == "" || c.Name == "" || seen[c.ID] {
        return history, ErrReply
    }
    seen[c.ID] = true
}
for _, c := range reply.Calls {
    if err := ctx.Err(); err != nil {
        return history, err
    }
    messages = append(messages, Message{
        Role: "tool", ReplyTo: c.ID, Text: execute(c),
    })
}
```

`seen` 的寿命只有一批。`ReplyTo` 引用具体调用。模型给出的两项要求都放在同一条助手消息中，必须先保存这条消息，再放两条结果。否则第二次请求里会出现没人提出过的结果。

运行 `go test -v ./_work -run '^Test04'`，要求日志为 `请求 1 条 → 两个工具 → 请求 4 条 → 完整历史 5 条`。把 `ReplyTo: c.ID` 临时改成 `ReplyTo: c.Name`，最终价格本来仍是 21，但测试模型会拒绝这次请求。改回来。

## 4　到原版 DSH 找出同一个循环

1. **外层谁重复？** 从 [`turn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L314-L358) 看 `turn/start`、`step/start` 和 `await this.step`。原版在每一步之前还会准备输入和运行配置，重试可以发生在一步内部，不能直接拿 HTTP 次数当作原版步数。
2. **谁先保存助手？** 从 [`assistant/message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555-L570) 读到 `toolCalls.length`。它先记录助手，再筛工具块。还要先处理输出达到长度上限等终止原因。
3. **结果怎么回来？** [`tools.execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L571-L581) 执行后可能直接结束，也可能返回 `null` 让外层继续。翻到 [`adapter.requests`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L508-L520)，看原版测试怎样检查第二次请求中的 `toolCallId`。原版这个用例只有一个 echo，我们故意用两个工具逼出配对错误。

[Go `runObserved`](../go/harness/runtime.go) 中的 `start` 和 `settle`、[TS `run`](../ts/runtime.ts) 中的 `tool.request` 和 `tool.result` 还能向观察者报告进展。课程普通路径把最后一次机会留给模型解释工具结果。这个预算策略不能直接套到原版的全部调度分支。

## 进阶实作　第一张票已经订出去了，第二个 ID 才发现重复

把总价查询换成订座。模型请求订两张票，给出的 ID 却是 `a, a`。如果先订第一张，再检查第二个 ID，即使最终返回错误，也已经占了一个座。该在哪一层阻止这件事？

```sh
go run ./cmd/learn -deep 04
go test -overlay=./_deep04/overlay.json -v ./harness -run '^TestDeep04'
```

编辑 `_deep04/runtime.go` 的 `validCalls`。[本关测试](../go/harness/deep04_test.go) · [运行时原文件](../go/harness/runtime.go)

`-overlay` 是 Go 的构建参数。这次构建用 `_deep04/runtime.go` 代替 `harness/runtime.go`。去掉这个参数，就回到仓库原版。两种测试可以交替运行。命令要在 `go` 目录执行，打开编辑器时认准 `_deep04`，测试输出中的源文件名有时仍指向原路径。

1. **先跑坏输入。** 测试中的 `fixedBatch` 每次只给一批请求。起点只查空 ID，工具体的 `runs++` 会暴露已经执行的动作。别先改模型，也别先补偿订座。
2. **写出拒绝条件。** 在本次调用里建 `map[string]bool`。逐项验证函数类型、非空名称、非空 ID，查重后登记。如果只用名称去重，买两张不同座位的合法请求也会被挡下。
3. **判定检查的作用域。** 合法批次 `a, b` 连续两次一共要运行四次。用包级变量记录 ID 会误拒第二批。参数能不能反序列化则交给工具分派，这两道检查对整个回合的影响不同。

对照原版 [`pending.size`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L130-L146)。它在序列化 Messages 历史时构造集合，检查重复调用和后续配对。课程的 `validCalls` 在 [Go 循环](../go/harness/runtime.go) 中还能于工具执行之前拒绝坏批次。能在原版序列化器里搜到“重复 ID”不能证明首次执行前也有同一保证。请指出两个检查点之间可能出现哪些副作用。

**反向练习**　[只断言 ErrBudget 能发现工具偷偷执行过吗](prove.md#04同样的错误码有没有多执行一次)。运行 `go run ./cmd/learn -prove 04`，用自己的测试区分三处故障。

## 过关题

在 `go` 目录运行 `go run ./cmd/dsh run 'report 3'`。这里跑的是完整 Go 程序，练习文件仍然独立。为什么输出里有 8 个事件，却找不到第 5 条助手消息的完整对象？一边是观察者看的运行记录，一边是模型看到的历史。第 8 章要同时拿到这两种证据。

还有一处危险。到目前为止，只要 `execute` 认识名称就会执行。如果这个用户只能查看目录状态，谁来拦住第二项？

[失败用例](../go/learn/04_loop_test.go) · [Go 参考实现](../go/learn/04_loop.go)

---

[03 把一句建议变成受约束的函数调用](03-call.md) ← [全书目录](README.md) → [05 从工具清单到执行权限](05-policy.md)
