# 08 换上仓库里的运行时，检查第二次请求

到第 7 章，你能独立写出最小的工具循环。现在打开 [仓库的 Go 运行时](../go/harness/runtime.go)，会看到重试、SDK 回调、压缩、并行调度。第一次读先跟一条能跑通的路径。我们给自己的小循环和仓库程序同一条 `report 3`，都只允许查状态。怎样知道它们真的走了同样的路？

本章开始编译项目里的 `dsh-lesson/harness`。请保留完整仓库，包括 `go/internal`。首次构建可能需要下载 Go 模块。后面的命令依然只用 Go，TypeScript 是另一份可核对的实现。

## 先把自己写过的 Go 代码找回来

左边打开[第 04 章的 Loop](../go/learn/04_loop.go)，右边打开 [harness.Run](../go/harness/runtime.go)。先别从上往下读整个文件。`Run` 把最后几个参数设成 `nil, nil, 0, nil`，所以这一趟 `sdk == nil`。暂时划掉需要 SDK 的分支，只跟着 `call-2` 走。

| 你已经写过的代码 | 仓库里的落点 | 这一步要回答的问题 |
| --- | --- | --- |
| `model.Complete(ctx, messages)` | `complete(ctx, messages, definitions)` | 新增的第三个参数由谁决定？看[注册表的 Definitions](../go/harness/tools.go)。 |
| `reply.Calls[1]` | `answer.ToolCalls[1].Function` 和外层的 `ID` | `catalog_total` 是操作名。若一批里算两次价，哪个字段还能区分它们？ |
| `p.Guard(Catalog)` 包装函数 | [`stepRegistry.Dispatch(call)`](../go/harness/tools.go) | 第 2 项有没有进到算术函数？只看清单，还是要看执行时的拒绝？ |
| `Message{ReplyTo: c.ID, Text: ...}` | `settle` 里构造 `ToolCallID`、`Content` 和 `IsError` | 拒绝需要一条与请求配对的结果。少回一条，下一次请求还能对上吗？ |
| `return messages, nil` | `return Draft{..., turnMessages}, nil` | 两个切片长度在第一次对话里相等。第二次还相等吗？ |

Go 的接口在这里会帮你发现一次真实的迁移成本。把 `var _ harness.Model = (*Recorder)(nil)` 写在 `_work/08_trace.go` 的类型声明后面。它只在编译时检查方法签名，不发请求。把等号右边的 `(*Recorder)(nil)` 换成 `Recorder{}`，重跑测试，编译器会指出 `Complete` 使用了指针接收者。改回来。再想想，为什么第 02 章的 `ModelFunc` 即便有同名方法也不能直接传给 `harness.Run`？除了第三个参数，两个包的 `Message` 也是各自定义的类型。

## 1　答案一样，证据却不够

```sh
go run ./cmd/learn 08
go test -v ./_work -run '^Test08'
```

先到 `08_trace_test.go` 的 `Test08Trace` 看两个入口。`Loop` 用你前五章写好的模型、授权和工具。`harness.Run` 用仓库的 `Scripted` 和 `NewRegistry("status-only")`。两个答案都是 `catalog:ok | tool_denied`，真实循环还产生了 8 个事件。第一个失败是“要观察两次模型调用，得到 0 次”。后面还有一处来自 `Test08Delta` 的失败，第 5 节会用它检查旧历史。

在 `_work/08_trace.go` 里，`Recorder` 已经把调用交给了真正的模型，自己什么都没留下。做一个实验，暂时只在函数开头加一句 `r.Steps = append(r.Steps, Exchange{})`。失败位置应该移到清单检查。只有次数仍无法说明模型收到了什么。

## 2　先确定观察点

拿出第 4 章的五条消息。先把本次要看的信息填进表格，注意第一行工具**可见数**和工具**请求数**为什么不同。

| 第几次进入 Complete | 入口的角色序列 | 入口公布的工具 | 出口要求的动作 |
| --- | --- | --- | --- |
| 1 | user | catalog_status | call-1 查状态，call-2 算总价 |
| 2 | user、assistant、tool·call-1、tool·call-2 | catalog_status | 无，给最终答复 |

观察模型边界比在循环中到处插打印语句更稳定。`Recorder` 满足 `harness.Model`，内部持有另一个 `harness.Model`。它把输入、输出中需要验证的结构复制下来，原样返回内部结果。消息正文、工具参数、请求头都不需要保留。

## 3　写一个不会改变对话的装饰器

先处理 `in`。工具消息要把 `ToolCallID` 接到角色后面，否则两个 `tool` 交换位置也看不出来。再遍历 `defs`，只复制 `Function.Name`。这两件事发生在模型执行前。

```go
step := Exchange{}
for _, m := range in {
    role := m.Role
    if m.ToolCallID != "" {
        role += " · " + m.ToolCallID
    }
    step.Roles = append(step.Roles, role)
}
for _, d := range defs {
    step.Tools = append(step.Tools, d.Function.Name)
}
```

真正调用一次内部模型。把它要求的调用另存一列。注意指针接收者 `*Recorder`，如果改成值接收者，`append` 更新的是副本里的切片头。

```go
out, err := r.Inner.Complete(ctx, in, defs)
for _, c := range out.ToolCalls {
    step.Requests = append(step.Requests, c.ID+" · "+c.Function.Name)
}
r.Steps = append(r.Steps, step)
return out, err
```

运行 `go test -v ./_work -run '^Test08'`。期望看到第二次请求的末尾是 `tool · call-1 tool · call-2`，最后给出 `catalog:ok | tool_denied`。这份记录器属于一次串行对话。不同 goroutine 不能随意共享和追加同一个 `Steps`。

## 4　并排读仓库与原版 DSH

现在回到 [Go `runObserved`](../go/harness/runtime.go) 和 [TS `run`](../ts/runtime.ts)。第一次沿 `sdk == nil` 的普通路径走。跳过压缩、重试回调，在这四处停住。

| 仓库位置 | 原版 DSH | 怎样核对 |
| --- | --- | --- |
| `stepRegistry.Definitions()` | [`canonicalHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L644-L653) | 记录本轮公布的名字。原版还要跟踪请求头版本。 |
| `complete(ctx, messages, definitions)` | [`boundaryMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L706-L724) | 观察消息角色与顺序。原版把冻结后的消息连同 toolHistory 交给 provider。 |
| `appendMessages(answer)` | [`assistant/message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555-L571) | 找出判断有无工具调用前写入助手消息的那行。 |
| `settle` 中追加 tool | [`tool/result`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L252-L266) | 还原调用关联。原版写会话事件并附带来源，普通课程路径直接追加消息。 |

最后读 [`secondMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L511-L520)。原版自己也把断言放在第二次请求上。我们的记录器刻意没有保存正文，所以还需借助第 7 章的测试服务验证字节内容。二者各能发现哪些错误？

## 5　同样答出 7，下一轮却忘了

假设上次已经执行了 `remember 7`，留下两条消息。这次发 `recall`，又产生两条消息。先给这四个空填数，再运行[第二个测试](../go/learn/08_trace_test.go)。

```text
旧历史 __ 条 → 发给模型 __ 条 → Draft.Messages __ 条 → 下一回合前应持有 __ 条
```

```sh
go test -count=1 -v ./_work -run '^Test08Delta$'
```

输出应该是 `2 → 3 → 2 → 4`。在 `runObserved` 的闭包 `appendMessages` 里给两个 `append` 各写一行注释。`messages` 从旧历史的副本开始，给下一次模型请求用。`turnMessages` 从空切片开始，只保存本回合新增的部分。两者从同一条新消息开始一起增长，起点却差了两条。

测试最后把同一个问题问了两遍，只变更历史的组装方式。

| 第三回合传入什么 | 你会观察到什么 | 如何解释 |
| --- | --- | --- |
| 直接用 `second.Messages` | `recall: (empty)` | 这里仍有一条写着 7 的助手回答，却找不到先前的用户指令 |
| `append(slices.Clone(first.Messages), second.Messages...)` | `recall: 7` | 两次问答都在，模型能读到用户最初留下的信息 |

自己制造一次故障。把 `kept := run(model, history, "recall")` 里的 `history` 改成 `second.Messages`，看到最后一条断言失败再还原。翻到[脚本模型的 recall](../go/harness/scripted.go)，找出决定这个区别的两个条件，消息角色必须是 `user`，内容还得以 `remember ` 开头。这是为了把历史丢失变成可重复的故障，真实模型可能从残存的回答中猜出 7。

从 [`App.run`](../go/harness/app.go) 沿 `Journal.Load → runObserved → Journal.Commit` 往下找。用普通 CLI 保存时，调用方负责把每一版展开一次，写入时只交出 `draft.Messages`。对照原版 [`deriveMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L778-L797)。先圈出 `surface.nodes`，再看内容代次改变后缓存怎样清空。原版会话可以改变当前可见的节点，简单拼接所有历史就不能保证还原下一次请求了。第 09 章会先动手做好普通 CLI 的版本存储，第 11 章再处理历史窗口。

## 自己设计一次反例

把记录器调用内部模型的那一行临时改成只传 `in[len(in)-1:]`。如果模型仍碰巧给出可接受的答案，应该在哪里发现历史损坏？记录器如果仍在调用前观察原始切片，自己的证据也可能在说谎。把断言放进接收方，用第 7 章的方式验证实际到达的请求。改回后再跑全部练习。

下一章离开函数作用域。进程结束时 `Steps` 和 `messages` 一起消失，如何让另一个进程接着回答？

[失败用例](../go/learn/08_trace_test.go) · [Go 参考实现](../go/learn/08_trace.go)

---

[07 从断断续续的字节还原工具调用](07-stream.md) ← [全书目录](README.md) → [09 重启之后，谁还记得单价](09-store.md)
