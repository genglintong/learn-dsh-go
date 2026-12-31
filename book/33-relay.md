# 33 显示已送达，消息就能从日志里找回吗

价格文件改好了。你把复核交给 `price`，它正在等模型回答。运营同事这时候说「还要算税」。父任务调用 `send_message`，拿到 `message delivered to agent price`。如果立刻关掉整个进程，下一次打开，算税这件事还在吗？

先在 `go` 目录跑一个真的进程交接。这里把方向倒过来，让库存子任务把结果交还给正忙的父级。两个方向都会经过同一个 `next-step` 收件箱。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestRelayRecovery$'
```

[测试里的两个进程](../go/cmd/dsh/sdk_handoff_test.go)只读临时项目和本地脚本模型。第一次看到“父级未读”时，库存任务已经结束。第二个进程只发了一次模型请求，没有重新派发。先找出哪条记录把两个进程连起来。

## 1　把回执拆成四个能观察的时刻

| 时刻 | 谁能看到 | 能下的结论 |
| --- | --- | --- |
| 发出工具结果 | 发送方 | 目标接受了输入 |
| 写下 `agent/inbox/spliced` | 下一个进程 | 收件箱增加了一条，记录里有它的 ID |
| 写下 `user/message` | 历史回放 | 本次输入进入了历史 |
| 在后续 HTTP 请求中找到正文 | 模型入口 | 这次请求带上了输入。模型是否据此做对了事，还得查输出 |

前两行没有规定谁先谁后。顺着原版 DSH 的 [`sendMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L588-L605) 看，它先找出真正的接收者，把来源一起传给对方，返回的是被接受的消息 ID。写日志的是另一个对象。

打开 [`enqueueLive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L271-L285)。它先复制事件到内存，首次入队时启动计时器。[`LIVE_WRITE_BATCH_MAX_DELAY_MS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L34-L38) 是 200 毫秒。到点只触发刷新，不能拿一个 `Sleep(200*time.Millisecond)` 当作成功证明。再看 [`drainLive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L287-L315)，如果前一个刷新还在运行，后来者会等同一次工作。

这次对照里，官方程序返回回执后立刻被强制结束，曾留下没有新增消息的子日志。另一次保持进程运行，先看到请求上下文，随后才看到收件箱插入。即使同一版本两次结果不同，也可以用这个顺序解释。

## 2　给 Go 收件箱加一条失败路径

在 `go` 目录运行，先读 [Test33](../go/learn/33_relay_test.go)，再打开 `_work/33_relay.go`。

```sh
go run ./cmd/learn 33
go test -v ./_work -run '^Test33([^0-9]|$)'
```

起点有两个动作。先改内存，再唤醒等待者。最后才调用 `persist`。按这个顺序，让磁盘写入返回 `disk full`。现在问自己，等待者能不能读到一条重启后消失的消息？

只改 `EnqueueRelay`。先用旧长度作为插入下标。用 `if err := …; err != nil` 把失败留在修改内存之前。成功再把 ID 追加到切片，最后调用 `wake`。沿着成功和失败各走一遍。

| 输入 | 磁盘 | 内存 | 唤醒 |
| --- | --- | --- | --- |
| 原有 a，追加 b 成功 | a、b | a、b | 1 次 |
| 原有 a，追加 b 失败 | a | a | 0 次 |

复跑同一条 `go test`。再把 `wake()` 挪到 `append` 之前。即使函数返回时两份数据一样，回调里的检查也会失败。它检查的是**别人第一次能够观察你的状态时**数据是否完整。做完再对照[Go 参考实现](../go/learn/33_relay.go)。

## 3　把代码接回真实调用

从 [sendMessage](../go/cmd/dsh/sdk_message.go) 进 `deliverMessageLocked`。目标正在工作时，下一条消息交给 [queueStepInputLocked](../go/cmd/dsh/sdk_directory.go)。`recordLocked` 追加完成后，`appendStepInputLocked` 才更新切片并关闭等待通道。看 [TS 的 sendMessage](../ts/sdk.ts) 时也找出哪一次 `await` 结束后才允许继续。两端的课内实现都把收件箱写入放在成功回执之前，和上面的官方批量写入时机有差异。

要对比同一种故障，要把切点定成**已观察到完整插入，尚未观察到消费**。[共享实验](../tests/contract.mjs)用 HTTP 回环服务扣住第一份模型回答。对于原版还会读取完整的 JSON 行，等目标 ID 出现后才结束测试进程。启动、调度、文件写入各花多少毫秒，都不影响这个定义。

## 进阶实作　故意让收件箱写失败

```sh
go run ./cmd/learn -deep 33
go test -overlay=./_deep33/overlay.json -v ./cmd/dsh -run '^TestDeep33([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep33_test.go)会真的关闭测试日志，再让待睡眠的读者持有一个 `stepReady` 通道。先修 `queueStepInputLocked` 里的持久化，再调用已有的 `appendStepInputLocked`。不要在两处各追加一次。

修完，重新跑开头的两进程实验。它验证的是强制退出后能重新读到已经写下的通知。硬件断电、两个进程同时写同一份日志、消息已经被取走，都需要另外设计实验。下一章只把退出位置往后移动一条记录。

[32 报告部分完成](32-commit.md) ← [全书目录](README.md) → [34 两条消息已经出队，模型还没开始](34-reclaim.md)
