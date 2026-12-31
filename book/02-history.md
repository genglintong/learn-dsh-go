# 02 给模型一份不会被改坏的历史

先画两条消息，用户说“单价 7”，助手说“记下了”。这时再问“单价？”。如果每次都只把新问题传给 `Ask`，即使两次选了同一个模型，第二次请求里也没有 7。我们要让调用方持有已经确认的对话，把本次输入和回复先放在一份草稿里。

## 1　做出一个看不见的错误

在 `go` 目录继续，上一章的文件会留下来。

```sh
go run ./cmd/learn 02
go test -v ./_work -run '^Test02'
```

打开 `_work/02_history.go`。`Chat` 已经把旧消息、新问题和回答拼在了一起。它甚至能答出 7。为什么测试还说 `append 改写了调用方的底层数组`？

看测试头三行的两个数字。`make([]Message, 2, 4)` 分配四格，`len` 只开放了前两格。`owner := history[:4]` 让第二个观察者看到全部四格。先往第三格写入 `keep`。拿笔把这三行执行一遍。

```text
时点                  0          1          2        3
原持有人看到          单价 7      记下了      keep     空
append(history,用户)  单价 7      记下了      单价？    空
append(pending,答复)  单价 7      记下了      单价？    7
```

`history` 的长度一直是 2。切片像一张写着起点、长度和可用容量的纸条。复制纸条，背后的四个格子仍然只有一份。`append` 发现容量足够，直接复用了它。只断言 `len(history)==2` 会漏掉这个错误。

## 2　由谁持有消息

第 1 章的函数只收字符串。本章把它升级成只有一个方法的接口 `Model`，输入变成 `[]Message`，输出是一个 `Message`。测试仍希望传函数，看看 `ModelFunc.Complete` 怎样让一个函数值满足接口。它只做一次转发，没有暗藏网络请求。

| 字段 | 本次请求里是什么 | 为什么保留 |
| --- | --- | --- |
| `Role` | `user` 或 `assistant` | 输入和回答即使文字完全相同，来源也不同 |
| `Text` | “单价 7”“记下了”“单价？” | 按时间顺序摆放，模型只看本次提供的部分 |
| `Calls` 与 `ReplyTo` | 都是零值 | 稍后要把工具请求与返回值配成对 |

这里约定模型在调用过程中**只读借用**输入。调用方决定是否接收新历史。比较下面两个签名，去掉返回值中的 `[]Message` 后，谁还有权决定要不要提交？

```go
type Model interface {
    Complete(context.Context, []Message) (Message, error)
}
func Chat(ctx context.Context, model Model, history []Message, prompt string) ([]Message, error)
```

## 3　把提交点移动到最后一行

按表中顺序每次改一步，随后重跑 `go test -v ./_work -run '^Test02'`。测试里的 `t.Fatal` 会在第一个错误处停下。出现下一条失败，说明前一个判断已经通过。

| 这一步改什么 | 重跑后会看到什么 | 还有什么被交出去了 |
| --- | --- | --- |
| 在 `import` 里只加 `"slices"`，把 `append(history, …)` 的第一个参数换成 `slices.Clone(history)` | `失败必须保留原历史` | 第三格的 `keep` 保住了。可模型拒绝“别提交”时，我们仍返回包含这个问题的三条消息 |
| 在模型调用的错误分支把 `return pending, err` 换成 `return history, err` | `空白输入不应触发调用或提交` | 失败时只返回两条了，可空格仍被发给了模型 |
| 在创建 `pending` 之前调用 `checkPrompt`。出错就返回 `history, err` | `当前版本不接受需要调用工具的回答` | 测试模型提出一个工具请求。此时还没有工具执行器，交出半截答复会让下一轮失去配对的结果 |
| 现在才导入 `"errors"`，拒绝角色不对或带工具请求的答复 | `Test02History` 通过 | 只有完整问答可以出现在新历史里 |

先用表完成这四次修改，再对照完整函数体。Go 会拒绝未使用的导入。如果第一步就看到 `"errors" imported and not used`，先去掉它，到最后一步再加回。

```go
if err := checkPrompt(ctx, prompt); err != nil {
    return history, err
}
pending := append(slices.Clone(history), Message{Role: "user", Text: prompt})
reply, err := model.Complete(ctx, pending)
if err != nil {
    return history, err
}
if reply.Role != "assistant" || len(reply.Calls) > 0 {
    return history, errors.New("expected text reply")
}
return append(pending, reply), nil
```

运行 `go test -v ./_work -run '^Test02'`。你应该能逐句解释“旧历史 2 条 → 请求 3 条 → 成功后 4 条；失败仍是 2 条”中每个数字从何而来。

## 4　对照原版 DSH 的三个所有权边界

- **跨边界接收。** 原版 [`snapshotSessionEvent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L136-L143) 对借入的事件做结构化克隆，再交给自身管理。`slices.Clone` 只复制外层元素，`Calls` 里的参数字节仍可能共享。如果允许模型保留或修改它们，本章的约定就不够了。
- **拼出请求。** 在 [`deriveMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L704-L724) 看原版怎样从会话推导消息、冻结对象，并单独带上工具历史。我们的模型借用的是 `pending`，少了不可变检查和事件到消息的投影。
- **接受回复。** [`assistant/message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L553-L569) 先把助手消息放进会话，再判断有哪些调用。这里的 `Chat` 还没有工具配对能力，主动拒收有调用的回复。下两章将拆掉这个限制。

在 [Go `runObserved`](../go/harness/runtime.go) 里搜索 `turnMessages`，在 [TS `run`](../ts/runtime.ts) 找同名变量。把“给模型看的历史”和“本回合要新增的部分”分开，是后面做压缩和持久化的前提。

## Go 进阶实验

把练习中的 `slices.Clone(history)` 改成 `history[:len(history):len(history)]`，同时移走不用的 import。重跑测试。这个三下标表达式让下次追加必须扩容，所以能保护第三格。它是否也能保护追加**之前**对 `history[0]` 的改写？再复制一条带 `Args` 的消息，修改 `Args[0]`，亲眼检查浅拷贝的边界。实验结束后恢复你选择的正确版本。

有了历史，模型仍然只能相信“单价 7”这句话。下一章把价格收回到程序里，让模型只提交购买数量。

[失败用例](../go/learn/02_history_test.go) · [Go 参考实现](../go/learn/02_history.go)

---

[01 第一次模型调用，谁负责按下发送键](01-ask.md) ← [全书目录](README.md) → [03 把一句建议变成受约束的函数调用](03-call.md)
