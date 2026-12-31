# 361 两次更新排队时第一项失败了

监听同一个文件已经不会同时刷新。现在把包清单和补丁各保存一次，两个监听器仍可能一起进来。再加一个从模型工具发起的停用请求，三个入口都要改同一张实例表。把互斥范围提高到整个宿主。

在 `go` 目录运行

```sh
go run ./cmd/learn 361
go test -v ./_work -run '^Test361'
```

在 `_work/361_reloadqueue.go` 补全 `ReloadTurns`。先读[用例](../go/learn/361_reloadqueue_test.go)，再对照[参考实现](../go/learn/361_reloadqueue.go)。

## 先把两类失败分开

小练习只列出真正进入回调的操作。`save, fail, retry` 都要出现，因为第二项运行过才返回错误。`save, nested, next` 只留下首尾。中间那一项如果在外层回调里排队并等待自己，就会死锁。

原版 DSH 的 [`executing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L268-L275) 保存异步操作所在的上下文。进入同一队列时先检查这个标记。再看 [`operations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L268-L276)，它把当前结果交给调用方，给后续操作留下一个无论成功失败都会结束的等待点。[`closing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L357-L365) 在关闭服务时阻止新任务开始。

尝试让后继直接等待前一个可能失败的 Promise。第一个回调报错后，后继可能直接收到拒绝，根本没有执行。这解释了为什么调用者拿到的结果和队列保存的完成信号要分开。

## 进阶实作　交接独占操作的完成信号

```sh
go run ./cmd/learn -deep 361
go test -overlay=./_deep361/overlay.json -v ./internal/hmr -run '^TestDeep361'
```

在 `_deep361/queue.go` 重建 [`RunExclusive`](../go/internal/hmr/queue.go)，用[进阶测试](../go/internal/hmr/deep361_test.go)检查。

## 用 Go 通道安排三次交接

先在短锁里取出前一项的完成通道，为自己放入一个新通道，再释放锁。等待前一项完成后，带上当前事务的 context 执行回调。返回时用 `defer close(done)` 交还顺序。回调内若操作同一个管理器，必须传递收到的上下文。

中间一位排队时取消，也不能立即关闭自己的完成通道。否则第三位就越过仍在运行的第一位了。Go 让取消者直接返回，由一个短协程等前项完成再传递信号。

进阶测试在第一项里试图重入，外层再主动返回错误。第二项必须照常执行，关闭后则一个也不能进。把它和 [TS 队列](../ts/hmr.ts) 的 `AsyncLocalStorage`、`tail` 放在一起读。两边都不把上一次失败传染给下一次调用，排队取消的具体做法是 Go 侧的额外处理。

[360 连按三次保存会启动几次刷新](360-onechange.md) ← [全书目录](README.md) → [362 改了价格模块哪些插件要重载](362-importwalk.md)
