# 265 同一个进程为什么会误删自己的锁

上一章已经让两个不同进程互相等待。现在只有一个 Go 进程。它先保存一次，再保存第二次。第一轮清理函数由于错误处理和 `defer` 都调用了它，又执行了一遍。明明锁里的进程号完全匹配，为什么这一次删除反而会出错？

在 `go` 目录运行

```sh
go run ./cmd/learn 265
go test -v ./_work -run '^Test265'
```

在 `_work/265_lockrelease.go` 补全 `ReleaseTicket`。先读[用例](../go/learn/265_lockrelease_test.go)，再对照[参考实现](../go/learn/265_lockrelease.go)。

## 纸上演一遍同一个进程的两次获取

| 顺序 | 动作 | 此时谁拥有锁 |
| --- | --- | --- |
| 1 | 第一次获取，得到 `first` | 第一项操作 |
| 2 | 调用 `first()` | 无 |
| 3 | 再次获取，得到 `second` | 第二项操作 |
| 4 | 误调 `first()` | 仍应属于第二项 |

把 `ReleaseTicket` 暂时写成直接返回 `remove`。运行测试，观察同一个清理动作被执行了几次。进程号描述的是进程，不能单独代表某一次获取。把 `sync.Once` 放进构造函数，再让返回的闭包捕获它。为什么不能把它做成包变量？第二次获取也应该有一次自己的释放机会。

## 进阶实作　把锁的释放权限定在一次获取

```sh
go run ./cmd/learn -deep 265
go test -overlay=./_deep265/overlay.json -v ./internal/atomicwrite -run '^TestDeep265'
```

在 `_deep265/lock.go` 重建 [`Acquire`](../go/internal/atomicwrite/lock.go)，用[进阶测试](../go/internal/atomicwrite/deep265_test.go)检查。

## 回到真实锁文件

```sh
go test -race -count=5 ./internal/atomicwrite ./internal/profile -run '^(TestDeep265Acquire|TestProfileRelease|TestProfileLock)$'
```

独占创建确保两个合作写者不能同时拿到同一路径。进入等待前检查取消，等待过程中让定时器和取消信号竞争。成功时返回 `sync.OnceFunc` 包装的清理动作。先看 [TS 的 writerLock](../ts/pid-lock.ts)，它在第一次异步读取之前就标记已释放。如果把赋值移到等待返回之后，两个重叠的调用可能都以为自己是第一次。

## 原版 DSH 如何收住清理范围

[`exclusive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L210-L216) 对配置目录下的 `package.json` 使用文件锁，让编辑和其他合作写入共享同一个排队点。[`withFileLock`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts#L258-L271) 排他创建锁文件，并在竞争时退避等待。看 [`operation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts#L281-L292) 周围的 `try` 和 `finally`，原版在一次回调结束时统一解锁，清理函数没有交到外部。

课程将获取与释放分开，方便多个文件写入器共用。重复释放的回归是这种接口额外带来的问题。能复现它说明我们应收紧 Go 和 TS 的接口，不能据此推出原版也有同一缺陷。

[264 看到锁文件该等还是接管](264-lockowner.md) ← [全书目录](README.md) → [266 文件刚读过为什么还会改错](266-patchguard.md)
