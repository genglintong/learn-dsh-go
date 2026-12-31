# 197 为什么恢复要多读一条旧事件

## 一次空读取有两种可能

金额已经观察到第 2 号，标题到第 5 号，内部计数到第 4 号。最慢的金额下一条需要 3。假设你从 3 开始读，结果为空。是文件确实停在 2，还是一次异常恢复让文件只剩 0 和 1？仅凭空数组无法作答。

把起点往前移一条，读第 2 号开始的区间。如果读到 2，至少还看得到旧位置。若这一段仍为空，已知末尾只能算到起点之前的 1。手里的金额已经超出了日志。程序可以要求调用者拿来完整日志，避免伪造一次成功的恢复。这个技巧能识别长度问题，无法鉴别同长度的正文是否被换过。

在 `go` 目录运行

```sh
go run ./cmd/learn 197
go test -v ./_work -run '^Test197'
```

在 `_work/197_overlap.go` 补全 `FirstLogRead`。先读[用例](../go/learn/197_overlap_test.go)，再对照[参考实现](../go/learn/197_overlap.go)。

## 把下一条和第一条分开记

1. 各单元下一条需要的位置分别是 3、6 和 5。取最小值得到 3。即使一个单元没有公开视图，它也要继续计算。
2. 为了带回一条重叠事件，得到 `max(0, 3 - 1)`。练习对有效行直接取已观察位置的最小值，效果相同。
3. 把金额算法的版本升级。旧行失效，新算法必须读第 0 号。最后试一次没有注册任何单元的情形，返回无需读取。

## 原版 DSH 如何利用重叠

[`restoreFloor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L637-L648) 计算磁盘读取的起点。[`cursorBefore`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L262-L265) 给出该位置以前的游标。[`restore`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L711-L736) 用实际读到的末尾判断缓存有没有超前。它还会根据各行自己的进度决定真正开始应用的地方。

## 进阶实作　计算带重叠的起读位置

```sh
go run ./cmd/learn -deep 197
go test -overlay=./_deep197/overlay.json -v ./internal/projection -run '^TestDeep197'
```

在 `_deep197/registry.go` 重建 [`Floor`](../go/internal/projection/registry.go)，用[进阶测试](../go/internal/projection/deep197_test.go)检查。

对照 [TS 的 floor](../ts/projection-cache.ts) 和 [Go 的 Floor](../go/internal/projection/registry.go)。本章验证的是起读算法及提供给它的区间。课程 SDK 打开会话时仍要完整校验 V4 日志。能算出这个位置，并不等于 SDK 重启已经少读了这些字节。下一章会把算出的起点实际用在测试的尾段切片上。

[196 升级日志时为什么还能看见旧标题](196-oldcaption.md) ← [全书目录](README.md) → [198 已经加过的七块钱不能加第二遍](198-rowresume.md)
