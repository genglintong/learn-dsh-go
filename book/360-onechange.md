# 360 连按三次保存会启动几次刷新

一次保存可能先创建临时文件，再替换目标。你还可能在前一次刷新读补丁时又按了两次保存。每个通知都开一个协程会同时操作实例，遇到忙就丢弃通知又会漏掉最后一次。用两个布尔值模拟这段时间。

在 `go` 目录运行

```sh
go run ./cmd/learn 360
go test -v ./_work -run '^Test360'
```

在 `_work/360_onechange.go` 补全 `DirtyPasses`。先读[用例](../go/learn/360_onechange_test.go)，再对照[参考实现](../go/learn/360_onechange.go)。

## 手推一次连续保存

把 `change` 理解成配置可能需要重新读，把 `done` 理解成这一轮刷新已经返回。每次刷新读取当前完整内容，通知本身不携带必须逐条执行的编辑指令。

| 收到 | running | dirty | 已经启动 |
| --- | --- | --- | --- |
| 首次 change | 真 | 假 | 1 |
| 第二次 change | 真 | 真 | 1 |
| 第三次 change | 真 | 真 | 1 |
| 首次 done | 真 | 假 | 2 |
| 再次 done | 假 | 假 | 2 |

把三次保存之间都插入 `done`，结果就变成三轮。合并成立的前提是刷新读取的是最新状态。要是每个事件代表了一笔独立的收款，就不能这么合并。

原版 DSH 的 [`onChange`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/watch-config.ts#L55-L65) 先看文件名，再置位。沿 [`dirty`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/watch-config.ts#L63-L78) 看清空时机，进入异步刷新之前就把标记清掉。若在完成之后才清，等待时发生的通知就被抹掉了。[`dispose`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/watch-config.ts#L90-L106) 还区分从外部关闭和刷新过程中卸载自己。

## 进阶实作　让一次额外刷新记住多次保存

```sh
go run ./cmd/learn -deep 360
go test -overlay=./_deep360/overlay.json -v ./internal/hmr -run '^TestDeep360'
```

在 `_deep360/watch.go` 重建 [`Watch`](../go/internal/hmr/watch.go)，用[进阶测试](../go/internal/hmr/deep360_test.go)检查。

## 把两个布尔值变成两个协程

Go 的一个协程采样文件，另一个串行调用刷新。容量为一的 `dirty` 通道只存一次尚未执行的通知。通道已满时不阻塞，刚好表达上表第三行。第一个测试动作是创建一份已有的文件，看启动时是否会读一次，接着验证重复登记和关闭后重新登记。

再运行 `go test -v ./internal/hmr -run '^TestHMR(Coalesce|Drain|Recovery|Missing)$'`。让刷新变慢、失败或在父目录创建前启动，最终都要核对实际看到的状态。对照 [TS 的信号循环](../ts/hmr.ts)。不同系统可能为同一保存发出不同数量的原生通知，不能靠统计底层事件总数判定成功。

[359 监听一个还没有创建的配置文件](359-watchroot.md) ← [全书目录](README.md) → [361 两次更新排队时第一项失败了](361-reloadqueue.md)
