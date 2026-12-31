# 23 消息先到了，为什么还会一直等

`lead` 派出了查价任务。它有事要等，又不想每一秒查询一次名单。你给它一个 `wait_agent` 工具，等到 `price` 有消息再继续。联调时出现两种怪事。一次是工具立刻说有消息，下一次模型请求里却看不到价格。另一次是收件箱已经有价格，工具还等满了 30 秒。

两次故障可以分别用一行 Go 写出来。前一种是等的时候取走了消息，后一种是只订阅未来的通知。

## 1　先决定这次等待到底等什么

把第 21 章的 `session/wait` 直接接给模型会发生什么？当前工具在父回合里运行。如果工具要等父回合结束，父回合又要等工具返回，两边就互相等住了。

| 谁在等 | 触发返回的事件 | 返回后谁还要工作 |
| --- | --- | --- |
| 客户端调用 `session/wait` | 当前树的工作已经结算 | 客户端核对完成原因 |
| 模型调用 `wait_agent` | 有下一步可用的新输入，或到达截止时间 | 同一回合继续请求模型 |
| 运行器准备下一步 | 拿到本步认领的消息 | 序列化消息和工具回执 |

原版 DSH 在 [`sendWaking`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1329-L1342) 判断父级是否空闲。空闲时可以排一个新回合，仍在运行时可向当前回合的下一步插入消息。新排队的普通用户回合不能唤醒这里的等待。想验证，就在纸上画两个队列 `nextTurn` 和 `nextStep`，把“明天再查一次”和“刚刚查到 42 元”放到不同的队列。

## 2　先投递，再等。谁把消息吃了

进入 `go` 目录。不要让第一条失败变成一次真正的 10 秒等待。

```sh
go run ./cmd/learn 23
go test -v ./_work -run '^Test23Pending$'
go test -v ./_work -run '^Test23([^0-9]|$)'
```

[第一个测试](../go/learn/23_wake_test.go)按顺序调用 `Post("m1") → Wait → Post("m2") → Claim`。起点在 `Wait` 里调用了 `b.Claim()`。第一次返回值看着没问题，最后一次只能取到 `[m2]`。在 `_work/23_wake.go` 里把这次读取换成观察长度。

```go
b.mu.Lock()
if len(b.pending) > 0 {
    b.mu.Unlock()
    return false, nil
}
// 暂时还没有输入，保持持锁，接下一段
```

对照原版 [`agent.inbox.nextStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/wait-agent.ts#L49-L57)。它只看未报告的消息 ID，结果是 `{"timedOut":false}`。ID 和消息仍在收件箱里。原版 [`waitForInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/wait-agent.ts#L23-L40) 还要求调用者是当前运行实例，并对同一个外层工具调用记住已报告的 ID。这样嵌套脚本重复调用不会在同一条消息上空转。课程只开放直接工具调用，暂时没有嵌套脚本的去重层。

## 3　先等，再投递。为什么不能把锁提前释放

想象你在上面的注释位置先解锁，再去建通道。把两边的语句按这个顺序排一遍。

```text
等待者                          投递者
看到 pending 为空，解锁
                                加入 m3，发现 ready 是 nil
                                没有等待者要叫醒，返回
创建 ready，开始接收
直到计时器到期
```

Go 的竞态检测可能根本不报警。即使每个字段的读写都单独加锁，**检查为空和登记等待也必须连在一起**。把下面几行紧接在上一个代码块之后。

```go
if b.ready == nil {
    b.ready = make(chan struct{})
}
ready := b.ready
b.mu.Unlock()
```

`Post` 在同一把锁下先追加消息，再 `close(b.ready)`，最后置空给下一次等待。为什么要复制到局部变量？发件人可能在你执行 `select` 之前已经把字段清空。读局部变量仍能立刻收到关闭信号，直接读 `nil` 通道会一直等。也别在等待时持有锁，`Post` 还要进来。

原版 [`onInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/wait-agent.ts#L60-L77) 在事件循环里先订阅，后读一次现有队列。到达早了，队列里看得见，到达晚了，回调收得到。[TS 的 StepArrival](../ts/sdk-spawn.ts) 也这样做。Go 用互斥锁保护同一个决定，不需要额外起一个轮询协程。

## 4　没有消息时，区分到期和放弃

```go
timer := time.NewTimer(timeout)
defer timer.Stop()
select {
case <-ready:
    return false, nil
case <-ctx.Done():
    return false, ctx.Err()
case <-timer.C:
    return true, nil
}
```

原版在 [`offInbox`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/wait-agent.ts#L40-L49) 统一拆掉定时器和监听器。这里一个邮箱最多保留一个尚未触发的通道，离开的调用方不留下等信号的 goroutine。撤销本次等待不能关闭别人的邮箱。

```sh
go test -race -count=10 ./_work -run '^Test23([^0-9]|$)'
```

打开 `Test23Arrival`。`testing/synctest` 让测试中受控的 goroutine 共用虚拟时钟，`synctest.Wait()` 等到它们阻塞再返回。我们先确认等待者没有偷跑，再投递 `m3`。下一次空等必须整整走过 10 秒虚拟时间。尝试去掉 `Post` 中的 `b.ready = nil`，观察旧信号如何让下次空等误报。测试结束后恢复。[完整邮箱](../go/learn/23_wake.go)

## 进阶实作　从收件箱接到真正的工具

```sh
go run ./cmd/learn -deep 23
go test -overlay=./_deep23/overlay.json -v ./cmd/dsh -run '^TestDeep23([^0-9]|$)'
```

打开 `_deep23/sdk_control.go` 的 `waitAgent` 和[进阶测试](../go/cmd/dsh/deep23_test.go)。这个错误版本还没收到输入就报告了到期。按三个观察点来改。

1. **参数边界。** 按原版 [`WAIT_INVALID_TIMEOUT`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/wait-agent.ts#L106-L116)，默认 30000 毫秒。先用 `catalogInteger` 拒绝小数，检查含端点的 `10000…3600000`，再换算成 `time.Duration`。范围外报 `WAIT_INVALID_TIMEOUT`。上面的基础邮箱只接收时长，阅读器用极短的时间演示到期，SDK 参数仍受这条规则约束。
2. **等待对象。** 用 `s.mu`、`s.directory.notices` 和 `s.stepReady` 替换基础邮箱的三个字段。成功、到期分别返回含布尔值的 JSON 文本，取消返回 `harness.ToolAborted`。测试故意把一条普通输入放进 `s.queue`，它不能提前唤醒本次调用。
3. **交给下一步。** 顺着 [queueStepInputLocked](../go/cmd/dsh/sdk_directory.go) 看一遍，写入 `agent/inbox/spliced` 后才追加和唤醒。搜索同文件 `startSDKStep`。子任务模式的 V4 日志会先移除认领的前缀，再记 `step/start` 和对应用户输入。此处如果抢先删掉，下一步即使收到了工具回执，也不知道查得的价格。

最后把[工具实现](../go/cmd/dsh/sdk_control.go)和[共用测试](../tests/contract.mjs)的 `pending notice`、`later notice` 放在一起读。前一种先准备好消息，后一种等工具进入等待才放行孩子。两种顺序都要得到一次回执、一次实际交付。读者还可以单跑下一章后的 `TestControlFlow` 检查模型确实同时拿到这两样东西。

[22 名单和名额](22-roster.md) ← [全书目录](README.md) → [24 追问 price 时，怎样接回它的上一轮](24-followup.md)
