# 180 进程已经退出，为什么不能立刻缩小缓冲

## 作业结束，模型还没来得及读

假设程序在一秒内就跑完了。运行时允许保留 8 字节，完成后为了给别的任务节省内存，只想保留 4 字节。如果完成回调先把剩下的 8 字节直接砍成 4 字节，模型的第一次读取就白白少拿了一半。两个观察窗口之前都见过结果，也不能证明模型已经拿到了。

在 `go` 目录运行

```sh
go run ./cmd/learn 180
go test -v ./_work -run '^Test180'
```

在 `_work/180_watchbudget.go` 补全 `UnreadFloor`。先读[用例](../go/learn/180_watchbudget_test.go)，再对照[参考实现](../go/learn/180_watchbudget.go)。

## 走一遍先结束后领取

用上一章的末端 15 和最早位置 7。模型的位置叫作 `cursor`，每个窗口另存自己的 `from`。试着写下这三次计算。

| 读取状态 | 模型尚未读取 | 结算裁剪目标 | 实际说明 |
| --- | --- | --- | --- |
| 模型从未读取 | 15 | 15 | 已丢的前 7 字节不会复原，现有的 8 字节全部留下 |
| 模型位置为 9 | 6 | 6 | 保留目标允许 6 字节，整块和字符边界仍会影响实际长度 |
| 模型位置为 15 | 0 | 4 | 按较小容量保存最后一段 |

如果工作流完成时已经把正文连同通知交出，[第 177 章](177-flowonce.md)的交付判定仍然有效。观察者读取与模型领取在两条路径上，工作流结果槽和连续输出也各自保存。

## 原版 DSH 怎样安排这两次收缩

[`modelCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L638-L648) 在结算前参与计算。唤醒等待者后，原版还会 [`emitOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L646-L657)，即使字节总数没变也能提示界面再查一次。模型真正消费时，[`readJob`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L486-L497) 先取出旧内容，再移动位置并裁剪，顺序不能反。

## 进阶实作　结算后暂时保住未读内容

```sh
go run ./cmd/learn -deep 180
go test -overlay=./_deep180/overlay.json -v ./internal/jobs -run '^TestDeep180'
```

在 `_deep180/ring.go` 重建 [`retainForReader`](../go/internal/jobs/ring.go)，用[进阶测试](../go/internal/jobs/deep180_test.go)检查。

沿 [Go 的 Consume](../go/internal/jobs/observer.go) 到 `advanceCursor`，对照 [TS 的 consume](../ts/jobs.ts)。在[共用场景](../tests/job-observer-scenario.mjs)找两次 `peek`。先看到从 7 开始的梨和字母，模型读过以后再看同一份记录，起点已经变成 11。

[179 前缀丢了一段，为什么还有两种缺口标记](179-watchtail.md) ← [全书目录](README.md) → [181 订了甲的进度，能看到乙的任务吗](181-watchscope.md)
