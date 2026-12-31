# 反向练习，给看似正确的实现写测试

`go test` 一片绿，能否证明没有重复扣款？只有在“第二次偷偷扣了款”会让测试失败时，这片绿灯才有说服力。前面是读断言、改函数。现在把函数交给别人维护，你只写验收测试。

## 怎么开始

在 `go` 目录运行 `go run ./cmd/learn -prove 04`。它生成 `_prove04/proof_test.go`。第一次会同时看到两句话。

```text
参考实现通过
发现 0 / 3 个故障
```

这是正常的起点，命令会返回非零状态。先运行 `go test -v ./_prove04` 看看为什么这条测试能通过。它只让模型说了声 `ok`，没有发出任何动作。接下来，**在 `TestProof04` 里面**增加能识别故障的输入和断言。需要分组时用 `t.Run`，其他同级测试函数不会被选中。

每次重跑同一条 `-prove` 命令，工具先对参考实现运行你的测试。参考实现通过后，分别在临时文件里改动一处判断或数据，再用 Go 的 `-overlay` 编译你的测试。每个错误版本单独运行。只有你的测试在正确版本通过、在错误版本失败，这一项才算发现了问题。编译失败、找不到测试、跳过整个测试、超时或 panic 都不能代替断言。识别全部三个故障后退出码为 0。

你可以在任一章单独试。不会修改 `learn`、`harness` 和 `_work`，也不执行浏览器里的代码。命令执行你自己在练习目录写的 Go 代码。与实际调试一样，先用固定的本地输入，避免依赖随机延时和外部模型。

## 04　同样的错误码，有没有多执行一次

```sh
go run ./cmd/learn -prove 04
go test -v ./_prove04
```

先只查第一处。对下面的函数调用，假设可用轮次为 1，模型还要求订座。

```go
runs := 0
reserve := func(learn.Call) string {
    runs++
    return "reserved"
}
model := learn.ModelFunc(func(context.Context, []learn.Message) (learn.Message, error) {
    return learn.Message{
        Role: "assistant",
        Calls: []learn.Call{{ID: "seat", Name: "reserve"}},
    }, nil
})
```

把这段放入生成的测试时，替换起点的同名变量，或用 `t.Run` 隔开作用域。把 `reserve` 传给 `learn.Loop`，最后的参数设成 `1`。第一遍只断言 `errors.Is(err, learn.ErrBudget)`。两个版本都能返回这个错误。第二遍再检查 `runs`。如果它等于 1，用户虽然收到了失败消息，却已经多了一笔订单。

余下两处换成两个工具请求。先让两个 ID 相同，检查**第一项**有没有被执行。再用不同 ID，让两项都回答 `"ok"`。单看最后的字符串能分辨两项传反了吗？在模型的第二次调用中记录 `ReplyTo`，分别对应第一次的两个 ID。

回到[第 04 章的原版 DSH 对照](04-loop.md#4到原版-dsh-找出同一个循环)，再沿 `pending.size` 找工具结果的配对约束。哪一项是协议要求，哪一项只是本课程为最后一次回答留预算的做法？把它写在你的断言旁。

## 07　收到文字、收到终止帧和回答完整是三件事

```sh
go run ./cmd/learn -prove 07
go test -v ./_prove07
```

打开 `_prove07/proof_test.go`，保留第一条正常路径。把 `frame` 单独交给 `DecodeSSE`，模拟已经读到一段内容就断线。再在内容与 `[DONE]` 之间加下面一帧，行后留一个空行。

```text
data: {"choices":[{"index":0,"delta":{},"finish_reason":"length"}]}

```

现在连接完整，模型却说内容被截断了。两个情形都需要得到 `learn.ErrStream`。最后换成两个工具片段，让编号 1 的 B 在编号 0 的 A 前面出现。断言要检查最终切片里每个调用的身份。写下“返回了两个调用”只能证明数量。

回到[第 07 章的协议对照](07-stream.md#5对照原版-dsh哪一层说了算)，在 `message_stop` 和 `stopReason` 附近找原版处理完整性的代码。上游 Messages 与这道题的 Chat Completions 使用不同的传输标记。

## 20　有两条消息就能收工吗

```sh
go run ./cmd/learn -prove 20
go test -v ./_prove20
```

打开 `_prove20/proof_test.go`。让启动名单始终是 A、B。先用容量 2 的通道装好两条通知，关闭后再调用 `Deliver`。不用真实 goroutine 也能构造乱序与重放。

| 通知顺序 | 业务回调 | 应该检查什么 |
| --- | --- | --- |
| B、A | 两次成功 | 回调收到 B、A，返回 `nil` |
| B、B | 第一次成功 | 第二次进不了回调，返回 `learn.ErrNotice` |
| 只有 B 就关掉通道 | 第一次成功 | 还缺一人，应为 `io.ErrUnexpectedEOF`，调用者可以识别这次中断 |
| B、A | 第一次就报错 | 只调用一次，错误身份通过 `errors.Is` 保留 |

回到[第 20 章的通知对照](20-delivery.md#5去原版-dsh-找两条通知)，用 `senderSessionId` 和 `notifySettlement` 解释来源和接收者属于谁。重复通知是练习刻意注入的异常，不能从这项实验推断上游会重复投递。

## 写完再核对

| 示例测试 | 重点复查 |
| --- | --- |
| [第 04 章](../go/internal/exercise/testdata/solutions/proof04_test.go) | 观察副作用的计数器放在哪一层 |
| [第 07 章](../go/internal/exercise/testdata/solutions/proof07_test.go) | 如何区分网络结束和模型输出结束 |
| [第 20 章](../go/internal/exercise/testdata/solutions/proof20_test.go) | 为什么表驱动测试要同时比较错误和回调次数 |

到这里再看[练习检查器](../go/internal/exercise/proof.go)。这种办法称为变异测试。三次都通过，表示你写的断言能区分这三处改动。它没有穷举所有错误。再选一处改动，先描述输入和可能损失，再决定观测哪一个值。

[回到全书目录](README.md) · [Go 与原版源码导读](reading.md)
