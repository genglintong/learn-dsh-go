# 38 谁有权接手一个还没写完的会话

回到第 33 章那个库存问题。第一份 SDK 还活着，父级正在等模型。子任务已经答完，父会话有一条没读的库存通知。此时再启动另一份 SDK，让它打开同一份日志。谁有权补写 `turn/end`？

先做一次预测。第一次尝试会被拒绝。强制结束原进程后重试，可以成功。两次观察，目录里可能一直都有同一个 `session.lock` 文件。哪里变了？

## 1　先练返回路径上的所有权

在 `go` 目录运行，先读 [Test38](../go/learn/38_lease_test.go)，再打开 `_work/38_lease.go`。

```sh
go run ./cmd/learn 38
go test -v ./_work -run '^Test38([^0-9]|$)'
```

把 `acquire` 看成租用一个写句柄。成功时返回 `release`，失败时什么也没拿到。`repair` 会修改历史，因此它的每次调用都必须落在写权的有效期内。

错版先执行 `repair`，最后才去拿锁。测试里第一位写者执行到一半，又让第二位写者尝试进入。不要靠休眠把它们错开。让第一次调用停在回调里，就可以稳定重现竞争。

按如下顺序修改 `WithOwnership`。

1. 先调用 `acquire`。若失败，原样返回错误，不碰日志，也不替别人释放。
2. 确定已经取得写权后再写 `defer release()`。看清这行是在登记退出时要做的事。
3. 返回 `repair()` 的执行结果。哪怕修复返回错误，也会经过刚才登记的清理。

对照[Go 参考实现](../go/learn/38_lease.go)。再故意让修复返回错误，确认第二次合法调用仍能取得写权。小练习把访问周期缩成一次函数调用，SDK 要一直保护到会话句柄关闭。

## 2　操作系统到底锁住了什么

原版 DSH 用 [`SessionWriteLease`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/lease.ts#L53-L77) 管理一份会话的写权。看 [`acquire`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/lease.ts#L70-L105) 的 POSIX 路径，跟进打开文件、非阻塞独占、核对文件身份三个步骤。`session.lock` 是用于找到文件的路径，写权由内核维护。

如果一位写者仍持有原来的文件，另一个进程删除路径再重建同名文件，两个写者可能锁住两个不同的文件。所以别用“锁文件已经很旧”作为接管依据。释放时看 [`release`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/lease.ts#L119-L135)，关闭描述符即可。Windows 使用另一种内核对象。这里只在 macOS 跑了实际进程竞争。

| 场景 | [Go 进入写路径](../go/cmd/dsh/sdk_native_timeline.go) | [TS 进入写路径](../ts/sdk-native-timeline.ts) |
| --- | --- | --- |
| 另一个进程仍持有写权 | `nativeSDKLease` 先检查，繁忙时返回 `session_already_open` | `acquireNativeSDKLease` 先取得句柄，失败就停止 |
| 已取锁，打开日志失败 | 函数返回前立即释放 | 失败路径执行释放函数 |
| 打开成功 | 释放责任移交给 `sdkTimeline.close` | 委托给 [SDKTimeline](../ts/sdk-timeline.ts) 的关闭路径 |

Go 的 [Acquire](../go/internal/filelock/lock.go) 比较已打开描述符与当前路径的文件身份。若在锁定过程中路径换了，原版会有限次重试，当前 Go 直接报错。这个差别不会靠增加等待时间解决。

## 3　把锁与消息交付放回同一条时间线

重新在 `go` 目录跑开篇的实验。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestRelayRecovery$'
```

现在按 [TestRelayRecovery](../go/cmd/dsh/sdk_handoff_test.go) 的顺序慢读。第一轮父级派发库存，第二次父级请求到达后，回环服务关闭 `reached` 通道，允许库存子任务回答。父级自己的回复仍被扣住。这里没有 `sleep`。

沿原版 [`notifySettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1322-L1346) 走一遍。父级正在工作时，通知走 `next-step`。若父级已经空闲，就走新回合。Go 的 [finishChild](../go/cmd/dsh/sdk_spawn.go) 在发布结束通知前先把输入交给父级，避免树上还有结果未交付时就让等待者返回。

等客户端观察到 `subagent.finished`，记下之前那次插入的消息 ID。此时尝试再拿写权，必须失败。然后只结束测试自己启动的第一个进程。第二个进程使用同一份临时项目和会话目录。打开之后先等一遍，应该还没有发模型请求。再问一次，库存结果和追问一起到达模型。断言按原消息 ID 统计交付，不能只数正文“17”出现几次。

## 进阶实作　把写权交给会话

```sh
go run ./cmd/learn -deep 38
go test -overlay=./_deep38/overlay.json -v ./cmd/dsh -run '^TestDeep38([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep38_test.go)依次做四件事。让打开不存在的日志失败。补好日志后取得一次写权。原句柄还在时连续尝试两次。关闭原句柄后再次打开。

用 `defer release()` 直接包住整个 `openNativeSDKTimeline` 会怎样？返回成功的那一刻锁就被释放了。应在打开失败时释放，成功则把释放函数保存在返回的对象上。保留原有迁移分支，两条失败路径都不能遗失清理责任。

最后跑[三方交接](../docs/original-dsh.md#进程退出时的交接)。那套实验还会让另一个完整 SDK 竞争，核对拒绝前后的日志长度和接手前后的锁文件身份。两种实验互相补足。它们只验证已经入队的结果。若进程在子任务写完自己的日志、父任务还没有收到通知时退出，两个文件并没有共同的事务，仍要单独对账。

[37 文件已经改过，工具结果却没有留下](37-outcome.md) ← [全书目录](README.md) → [39 三次检查给出不同意见，听谁的](39-verdict.md)
