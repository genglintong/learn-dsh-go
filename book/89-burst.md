# 89 三次变化，应该通知一次还是两次

假设一个文件在 0、3、6 毫秒连续保存了三次，分别对应版本 A、B、C。你希望编辑停下来以后再刷新一次索引，进度条却希望立刻显示第一份进度，过一会儿再补上最新值。两者都在减少回调次数，规则完全不同。

## 第一步　把输入和输出写在两条线上

将窗口设为 10 毫秒，先只输入 A。防抖要等到 10 才发，节流会在 0 立即发。加上 B 和 C，再用阅读器依次切换三种条件。

| 策略 | 在 3 和 6 发生什么 | 最终发送 |
| --- | --- | --- |
| 防抖 | 撤回原定的回调，从最新输入重新等 10 毫秒 | 16 的 C |
| 节流并补发 | 上次执行仍在 0，窗口末尾的候选从 B 换为 C | 0 的 A，10 的 C |
| 只发首项 | 窗口内忽略 B、C | 0 的 A |

在 `go` 目录运行

```sh
go run ./cmd/learn 89
go test -v ./_work -run '^Test89'
```

在 `_work/89_burst.go` 补全 `DeliverBurst`。先读[用例](../go/learn/89_burst_test.go)，再对照[参考实现](../go/learn/89_burst.go)。

在 `DeliverBurst` 里只保留一条待发送记录。每次读新输入，先检查上一条是否已经到点。若已经发送，就更新上次执行的时刻。输入结束后，还要看作用域是否会一直存在到候选到期。把关闭时刻改为 8，防抖分支不应再给出 C。

## 第二步　给节流再加一条 D

在 12 毫秒加一个新版本 D。若忘记记录 10 时补发的 C，程序会按 A 的时间判断窗口已过，12 立刻发出 D。正确答案是 20。`Test89ClosingTime` 的第二段专门检查这次偏移，先在纸上算，再运行。

## 第三步　原版 DSH 怎样处理已经排好的旧回调

先看 [`_schedule`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts#L110-L125)，每次新输入都清除旧定时器，作用域释放后旧包装函数失去触发能力。再分别读 [`throttle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts#L128-L143) 和 [`debounce`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer/src/index.ts#L145-L150)。前者按上次实际执行时间计算剩余窗口，后者对新输入重新等待完整窗口。

对照 [TS 调度实现](../ts/timer.ts)与 [Go 的 Trigger](../go/internal/timer/schedule.go)。Go 的旧回调可能已经被调度，恰好还在等锁。即便这时停止了计时器，也来不及阻止已经出发的回调。为每次输入增加序号，回调拿到锁后重新比对，发现候选过期就退出。释放锁再执行业务回调，允许回调内部再次输入。

## 进阶实作　保留最后一次更新并撤销旧回调

```sh
go run ./cmd/learn -deep 89
go test -overlay=./_deep89/overlay.json -v ./internal/timer -run '^TestDeep89'
```

在 `_deep89/schedule.go` 重建 [`Send`](../go/internal/timer/schedule.go)，用[进阶测试](../go/internal/timer/deep89_test.go)检查。

运行 `TestDeep89Burst`，检验 9、10、16 三个观察点，再关闭作用域。用 `npm run compare:timers -- "$DSH_UPSTREAM"` 从仓库根运行固定源码和 TS 实验。测试给原版提供受控时钟和最小作用域，只能证明这几个时间序列。文件监听和完整的 Cordis 加载器有各自的生命周期，不在这个实验里。

[88 没人等待的三个节拍，要补发吗](88-ticks.md) ← [全书目录](README.md) → [90 两个请求同时发出，哪一个先返回](90-rpcpair.md)
