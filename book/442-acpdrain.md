# 442 点了取消以后何时可以交出会话

最后一次操作是关掉编辑器标签页。假设模型还在返回结果，下一位使用者已经点了恢复。如果发出取消就立刻释放存储，上一位使用者的最后一条事件可能和新会话的输入交错。

`context.CancelFunc` 负责发出停止信号，调用它不会自动等待 goroutine 返回。我们要把两件事放在不同的同步点。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 442
go test -v ./_work -run '^Test442'
```

打开 `_work/442_acpdrain.go`，补全 `ReleaseDesk`。先读[测试输入和预期](../go/learn/442_acpdrain_test.go)，再核对[参考实现](../go/learn/442_acpdrain.go)。

## 第十步　让关闭过程有可观察的顺序

先把后台工作缩成两个回调。`Cancel` 请求停止，`Wait` 确认已经停下。用第三个回调表示释放会话。三个回调只往切片写一个词，因此无需猜测调度顺序。

1. 画空闲路径，没有请求，直接释放并把错误返回给调用方。
2. 画忙碌路径，先取消，后等待，再释放。把最后一次写盘错误传到最外层。
3. 换成运行时的 `record`。持锁读取当前请求，取得指向它的局部变量 `q`。释放锁之后，才可以等待 `<-q.done`。
4. 在另一条执行线上读 `server.begin` 的收尾。它要重新取得同一把锁，把 `inflight` 清空，并且完成本次回答。

## 用反例检查实现

把 `r.mu.Unlock()` 移到等待之后。关闭者拿着锁等 `done`，工作线程需要先拿到锁才能结束。两边都没有继续执行的条件。进阶测试用两个 channel 控制先后，并留一个短定时器让错误实现有机会报告失败。正确实现的执行先后完全由 channel 决定。

再把 `return r.session.Close()` 改成丢掉错误。程序不会死锁，读者却再也不知道最后写入是否失败。这是另一条独立断言。

## 原版 DSH 怎样处理这一步

- [`close`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/session.ts#L418-L432)　沿关闭路径查找正在接纳的请求和已经入队的请求。后续步骤依赖哪一种状态？
- [`cancelPrompt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/session.ts#L463-L479)　观察取消如何传到接纳控制器和 Agent。已发出取消不表示后续工作已经都完成。
- [`settleAfterQuiescence`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/session.ts#L482-L502)　检查空闲状态、事件序号、子树工作和输出队列。原版如何发现等待期间又发生的变化？

原版还会检查子代理树是否安静、等待输出队列，必要时根据会话序号再检查一次。Go 的连接层等待 `Prompt` 完成，后者依赖 SDK 的工作循环。TS 先中止控制器，再等待 `pending.done`。这个练习覆盖本会话的收尾顺序，不能单独证明所有嵌套子代理都已排空。

## 进阶实作　点了取消以后何时可以交出会话

```sh
go run ./cmd/learn -deep 442
go test -overlay=./_deep442/overlay.json -v ./internal/acp -run '^TestDeep442'
```

编辑 `_deep442/server.go` 中的 `close`。检查[进阶断言](../go/internal/acp/deep442_test.go)，再对照 [Go 运行时](../go/internal/acp/server.go)和 [TypeScript 的 `close`](../ts/acp.ts)。

从仓库根运行 `node --test --test-name-pattern='^DSH acp .*distinct sessions' tests/contract.mjs`，并排启动两个会话，保持第一个模型请求未结束。第二个会话应该先回答。取消第一个之后再用它继续对话。把本章的关闭与普通取消分别画一遍，只有关闭会交出这条连接持有的会话。

[441 编辑器为什么先收到一次用量更新](441-acpfeed.md) ← [全书目录](README.md) → [443 同一个模型为什么看见不同的工作说明](443-appsection.md)
