# 20 谁来接住先到的子任务结果

上午你把“查目录”交给 A，把“算总价”交给 B。B 先回答 `total:21`，接着又送了一次同样的结果。你收到了两条通知。现在能向用户确认目录正常、总价 21 吗？

不能。A 的状态还不知道。这个小例子把父任务带到第 12 章没有解决的地方。那一章是**一次模型请求内的几个工具**，结果必须按调用顺序写回。现在是**两个有各自模型循环的执行者**。较快的子任务可以先唤醒父任务，最终展示顺序交给业务决定。

## 1　数消息会漏掉什么

在 `go` 目录运行以下两条。先看 [Test20Delivery](../go/learn/20_delivery_test.go) 前半段，再回到 `_work/20_delivery.go`。

```sh
go run ./cmd/learn 20
go test -v ./_work -run '^Test20([^0-9]|$)'
```

起点接到一条就返回。它得到 `[child-b]`，少了 A。先自己改成循环两次，暂时别检查身份。现在第一条检查过了，接下来有两个问题。一是通道提前关闭时，Go 还能读出一个零值。二是 B 来两次也能满足次数要求。试着预测下面两条路径的区别。

| 收件箱 | 还缺谁 | 交给上层 | 状态 |
| --- | --- | --- | --- |
| 只有 A、B 的启动回执 | A、B | 无 | 等待 |
| 收到来自 B 的有效通知 | A | B 的结果 | 继续等 |
| 再收到 B | A | 不提交第二遍 | `ErrNotice` |
| 另一条路径，B 后收到 A | 无 | A 的结果 | 已收齐 |
| B 后通道就关闭 | A | 没有新结果 | `io.ErrUnexpectedEOF` |

先别急着问“怎么写 select”。先确定一个始终成立的条件。`waiting` 里的每个 ID 都已获准启动，而且还没被成功交付。

## 2　从回执建立等待集合

把 `"io"` 加回导入列表。对每个 `harness.Activation` 检查 `Kind == "activation"` 并且名字非空。这个练习只在一个进程内存活，ID 约定为 `"child-" + a.Name`。重复回执立即报 `ErrNotice`。如果没有任何回执，直接结束，不要从空通道等一个永远不会来的值。

```go
waiting := make(map[string]bool, len(started))
for _, a := range started {
    id := "child-" + a.Name
    if a.Kind != "activation" || a.Name == "" || waiting[id] {
        return ErrNotice
    }
    waiting[id] = true
}
```

为什么这个 map 不用锁？第 19 章有多个启动者竞争同一个名字。这里约定由一个 goroutine 读私有收件箱，只有它能改 `waiting`。通道传递值。谁可以写这条通道，仍然要靠宿主控制。让模型在回答里写 `child-a` 并不会给它发送者的身份。

## 3　接收、检查、交给业务、删除

把起点的一次 `select` 放进 `for len(waiting) > 0`。每收到一个通知，按下列顺序处理。

1. 同时等待 `ctx.Done()` 和 `notice, ok := <-in`。两者同时就绪时 Go 可以选择任一分支，所以接收后再检查一次 `ctx.Err()`。这样能挡住已经观察到的取消。如果回调执行中途才取消，回调仍需自己配合。
2. 若 `!ok`，通道已经关掉，还有 ID 没收到结果，返回 `io.ErrUnexpectedEOF`。换成 `range in` 试想一个不同的失败，所有孩子都交卷了，宿主还没关闭通道，循环会一直等。
3. 从 `notice.Source` 读四项。需要 `Kind == "subagent-settled"`、`Form == "notice"`、发送者还在等待集合里、`StopReason` 为 `completed` 或 `error`。任何一项不合就返回 `ErrNotice`。一份**失败通知**也代表这个孩子已经结束。要不要补救由父任务决定。
4. 调用 `handle(notice)`。回调返回错误就原样交给上层。成功后再 `delete(waiting, s.SenderSessionID)`。重复项会在下一次检查中被拦下。最后一份交付后立即返回，此后的迟到消息不在本轮的检查范围内。

```sh
go test -race -v ./_work -run '^Test(19|20)'
go run ./_work/cmd/team 3
go run ./_work/cmd/team 4
```

观察 `已收到` 两行。它们的次序允许变化。末行应分别是 `catalog:ok | total:21` 和 `catalog:ok | total:28`。打开[自己的命令所用的模板](../go/learn/cmd/team/main.go)。路由已经按 `started[0]`、`started[1]` 记住谁负责状态、谁负责金额。把组装方式改为按收到顺序拼接。下一次就算碰巧对了，也不能证明它正确。回到测试，用固定的 B、A 次序推翻它。

## 4　让真正的父模型等到通知

`team` 的拆分由 Go 代码预先决定。现在运行 `go run ./cmd/dsh delegate 'report 3'`。这次由模型请求 `subagent` 工具，父循环和子循环都调用 [Run](../go/harness/runtime.go)。沿 [Delegate](../go/harness/delegate.go) 看下面五个交接点。

| 执行者 | 拿到了什么 | 还看不到什么 |
| --- | --- | --- |
| 父模型第 1 次请求 | 用户输入、`subagent` 工具 | 目录工具 |
| 子模型 | 独立任务和两个只读工具 | 父历史、再次派生的能力 |
| 父模型收到工具回复 | `started subagent price` | 子任务最终答案 |
| 宿主收到 `Settlement` | 发送者、结束原因、可交付的文字 | 子任务的工具流水不自动进入父历史 |
| 父模型新回合 | 自己的历史和一份用户角色通知 | 此时没有新委派工具 |

这里列的是数据依赖。子任务可能在父回合结束前就交卷，所以 `done` 用了有缓冲的通道。最多接四个孩子，每人只发一次，容量四足够让发送者在父任务提前退出时也能返回。函数退出先取消再等待。把容量换成 0，并让父请求在启动后报错，想一想谁等谁。不要靠调大超时处理这种环形等待。

[课程 TypeScript](../ts/delegate.ts) 的 `notices` 记录到达顺序，等待者由 `wake` 唤醒。结束时 `AbortController` 中止网络请求，再等待子任务结束。两端都有全流程测试，故意让慢任务 A 必须等父模型看见快任务 B 的结果。若等全部执行者一起结束才交付，A 将没有机会完成。还验证了父模型报错时正在等待响应的连接会关闭。

## 5　去原版 DSH 找两条通知

先找一句真正由子模型写出来的话，再找一句由宿主说明“这个任务结束了”的话。把这两者混到一起，父模型可能误以为状态声明也来自子模型。

| 该看哪个函数 | 在上游跟踪什么 | 课程缩小了什么 |
| --- | --- | --- |
| [`watchLocalSettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1141-L1150) | 启动被接受后开始观察执行结果 | Go 把工作交给 goroutine，结果只投递一次 |
| [`this.message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/assistant-output.ts#L32-L44) | 非空助手消息能替代流式片段。空消息不能抹去上一次有效输出 | 子回合成功时只取 `Draft.Text`。失败不交付未完成的片段 |
| [`settlementSummary`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L106-L122) | 完成、取消、额度用尽与拒绝各自有不同说明 | 这里只分完成与错误。按不接收追问的子任务生成摘要 |
| [`closingText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L141-L164) | 只让非空文本进入这段通知。还要处理已经直接发过消息的情况 | `NewSettlement` 最多放一段最终文字，不包含工具历史 |
| [`senderSessionId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L168-L175) | 宿主标注通知来自哪个真实会话 | 练习用本次父任务内唯一的合成 ID。不能用它跨进程恢复 |
| [`notifySettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1323-L1340) | 检查父执行者还活着、归属同一棵树，再选择唤醒方式 | 命令持有父循环直到所有通知交付，每次启动新回合。没有忙时插入和后台续跑 |

核对[原版通知比较](../tests/upstream-delegation.spec.ts)。它实际调用原版的命名、spawn 配置和通知构造，把 `continuable` 设为 `false`，比较两端输出中的 `source` 和 `content`。原版进程内子任务默认还可续聊，`delegate` 命令选取一次性交付分支。下一章换到 SDK，让父子会话各自持有一份可恢复的历史。

**反向练习**　[给重复通知和中途失败的回调写一组反例](prove.md#20有两条消息就能收工吗)。运行 `go run ./cmd/learn -prove 20`，用自己的测试区分三处故障。

## 6　毕业验收，换一个没有标准答案的需求

把数量换成两种商品，A 单价 7、B 单价 9，都买三件。先写出**相同数量、不同金额**的失败测试。两次总价分别算对还不够，故意让 B 先回来，检查每个结果是否归到原商品。再让 B 因额度不足而失败。你会把订单标为完成、部分完成还是要求重试？在测试里写明你选择的业务后果。

最后把第一章的计数器搬过来。谁发起了模型调用？谁有权执行工具？谁能证明交付完成？每个答案都给出一条能推翻错误实现的输入，再在原版里指出负责同一个决定的代码。

[练习测试](../go/learn/20_delivery_test.go) · [Go 参考实现](../go/learn/20_delivery.go) · [对齐账本](../docs/parity.md)

---

[19 子任务还没启动完，名字归谁](19-spawn.md) ← [全书目录](README.md) → [21 父会话空闲了，整棵任务树就结束了吗](21-tree.md)
