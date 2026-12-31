# 88 没人等待的三个节拍，要补发吗

第 83 章里作业每隔一段时间拉取输出。作业结束以后，谁来取消下一次拉取？另一个模块如果在等一只永远不会再响的计时器，又该怎么退出来？

先认识“作用域”。在这里，它指一组资源共同接受某个所有者管理的时间范围。一个作业用自己的作用域登记轮询和强制停止的后备计时器。结算时调用一次 `Close`，这两项都要撤销。已经开始的回调还需要自行检查工作是否仍有效。

## 第一步　数读者，别数已经过去的时间

设周期为 10 毫秒，前 32 毫秒没有任何人请求下一次节拍。现在两个读者先后调用 `Next`。请先把第一位的答案写下来，再看下面的表。

| 时刻 | 在等的人 | 动作 |
| --- | --- | --- |
| 10、20、30 | 无 | 不存任何结果 |
| 32 | 甲、乙 | 按到达顺序登记 |
| 40 | 甲、乙 | 甲收到一个节拍 |
| 45 | 乙 | 此时关闭就返回关闭原因 |
| 50 | 若未关闭，乙还在 | 乙收到一个节拍 |

在 `go` 目录运行

```sh
go run ./cmd/learn 88
go test -v ./_work -run '^Test88'
```

在 `_work/88_ticks.go` 补全 `DistributeTicks`。先读[用例](../go/learn/88_ticks_test.go)，再对照[参考实现](../go/learn/88_ticks.go)。

在 `DistributeTicks` 中把每个返回位置先填成 `-1`，代表直到关闭也没有收到节拍。每次检查队首的到达时刻。队首尚未出现，本次作废。队首已经在等，只把它向前推进一格。刻意改成循环唤醒所有人，两个读者就会同时拿到 40，和实际行为不符。

## 第二步　原版 DSH 怎样叫醒等待者

这三处代码位于上游仓库自带的 Cordis 计时器。先读 [`timeout`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts#L31-L55)，回调需要取消，Promise 还需要明确拒绝等待。接着看 [`nextTasks`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts#L67-L86)，周期回调只取出队首。最后跟到 [`done`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts#L86-L105)，主动结束、主动抛错和作用域释放要给当前读者与下一位读者一致的终止状态。

[Go 的 Scope 与 Stream](../go/internal/timer/scope.go)用同一把锁解决“轮到我执行”和“所有者已经关闭”的竞争。拿到执行资格后才松锁运行任务，停止全部任务也不在锁内调用业务代码。每个 `Next` 返回容量为一的通道，正常关闭用 `io.EOF`，外部释放用 `ErrDisposed`。[TS 的 TimerScope](../ts/timer.ts)保留异步迭代器的 `next`、`return` 和 `throw`。

## 第三步　让登记表真正使用这个作用域

在 [Go 作业服务](../go/internal/jobs/registry.go)沿 `watch`、`cancel`、`settle` 读。前两处登记周期回调和一次性回调，结算时先关闭作用域，随后主动收取最后的输出。如果省略最后一次收取，短于轮询周期的命令可能一行都看不到。TS 的 [Job.settle](../ts/jobs.ts)也保留同样的末次读取。

## 进阶实作　一个节拍只给一名等待者

```sh
go run ./cmd/learn -deep 88
go test -overlay=./_deep88/overlay.json -v ./internal/timer -run '^TestDeep88'
```

在 `_deep88/scope.go` 重建 [`tick`](../go/internal/timer/scope.go)，用[进阶测试](../go/internal/timer/deep88_test.go)检查。

先别填空。起点应只在 `TestDeep88Iterator` 提示“第 40 毫秒应当交付一次”。为什么测试里刚声明 `Scope` 就写 `defer s.Close()`，后面还要手动关闭？手动关闭用来验证所有等待者都醒了。起点走不到那里，`t.Fatal` 会提前退出。去掉 `defer` 后，周期协程还在等下一次响铃，虚拟时钟发现测试函数已经结束又有人等着，便会再报一次死锁。把清理放回去，再补上队首交付。失败的读者也应当能看清自己写错了哪一步。

测试用 Go 的 `testing/synctest` 推进虚拟时钟，不需要真的等一分钟。试着让两个回调各自 `append` 同一张记录表，再带 `-race` 运行。虚拟时间只解决“什么时候醒”，不会替你同步共享切片。参考测试让记录器加锁，避免把测试自身的竞争算到调度器头上。

[87 工具到期，谁来报告超时](87-toolclock.md) ← [全书目录](README.md) → [89 三次变化，应该通知一次还是两次](89-burst.md)
