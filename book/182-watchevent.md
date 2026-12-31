# 182 关掉一个窗口，另一个为什么也停了

## 两个窗口刚好用了同一个刷新函数

把同一个刷新函数分别登记给两个窗口。关掉其中一个时，如果按函数值从表里删除所有相同回调，另一个窗口也收不到更新了。Go 中函数值本身更不能用等号来逐一比较。给每次登记一份独立身份，关闭窗口时原样交还。

在 `go` 目录运行

```sh
go run ./cmd/learn 182
go test -v ./_work -run '^Test182'
```

在 `_work/182_watchevent.go` 补全 `Unsubscribe`。先读[用例](../go/learn/182_watchevent_test.go)，再对照[参考实现](../go/learn/182_watchevent.go)。

## 从编号练习走到真实回调

先给三次登记发编号 1、2、3。移除 2，再移除 2，最后保持 `[1,3]`。用新切片收集仍在监听的对象，旧的快照不应该被这次操作改写。

现在故意把程序写错。让作业表在持有互斥锁时直接调用界面刷新。刷新函数立即调用 `ReadAt`，需要再拿同一把锁。先前的锁正在等刷新函数返回，刷新函数又在等锁，程序就卡住了。修复时按下面的顺序写。

1. 在锁内修改状态，复制事件和需要接收它的订阅。
2. 在锁外调用监听者。回调新触发的事件先排在后面，避免其他窗口看到倒序的状态。
3. 回调开始前检查这次订阅是否已取消。即使某个窗口刷新失败，其余窗口仍能接收。进阶测试还让回调在处理通知时主动注销自己。

## 原版 DSH 怎样保护事件分发

[`subscribe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/events.ts#L62-L73) 把清理动作绑定到当次登记。[`listener`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs/src/types.ts#L304-L315) 说明回调应当看到已经提交的状态，[`deliver`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/events.ts#L95-L101) 单独承接一次监听失败。原版同一线程可以同步分发，Go 要额外处理并发修改和互斥锁。

## 进阶实作　给每次订阅独立的停止函数

```sh
go run ./cmd/learn -deep 182
go test -overlay=./_deep182/overlay.json -v ./internal/jobs -run '^TestDeep182'
```

在 `_deep182/events.go` 重建 [`Subscribe`](../go/internal/jobs/events.go)，用[进阶测试](../go/internal/jobs/deep182_test.go)检查。

对照 [Go 的 flush](../go/internal/jobs/events.go) 和 [TS 的 emit](../ts/jobs-observer.ts)。两端都允许监听者查询状态并取消订阅，界面不能依赖回调来否决已经完成的写入。在 `go` 目录运行 `go test -race -count=10 ./internal/jobs -run '^TestObserver'`，实际回调会在收到登记通知后立即读一次输出。

[181 订了甲的进度，能看到乙的任务吗](181-watchscope.md) ← [全书目录](README.md) → [183 关掉服务之后，旧任务为什么还在列表里](183-watchremove.md)
