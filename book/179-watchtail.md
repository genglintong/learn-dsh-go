# 179 前缀丢了一段，为什么还有两种缺口标记

## 一个位置为什么有两种丢失信号

继续使用上章三个块，总长度是 6。这时程序又写入 `A🍐BCDE`，新块有 9 字节，总长度变成 15。假设最多保留最近 8 个字节。用[第 83 章](83-jobtail.md)的规则先去掉旧块，最新块仍装不下，只能去掉开头的 `A`。

在 `go` 目录运行

```sh
go run ./cmd/learn 179
go test -v ./_work -run '^Test179'
```

在 `_work/179_watchtail.go` 补全 `LostPrefix`。先读[用例](../go/learn/179_watchtail_test.go)，再对照[参考实现](../go/learn/179_watchtail.go)。

## 把最早位置标回原来的尺子

现在最早能看的位置是 `15 - 8 = 7`。虽然以前的数据不在内存里，后面的编号也不能从零重排。否则已读过前几块的窗口不知道自己应该接在哪里。

1. 窗口甲从 0 读，得到 `🍐BCDE`。请求的位置比 7 早，`lossy` 为真，说明甲错过了一段。
2. 窗口乙之前已经读到 7。读到同样内容，`lossy` 却为假。这个窗口没有漏读。
3. 两次看到的第一块都带 `gapBefore`。它跟着这块数据走，表示该块前面发生过裁剪或来源缺口。保持窗口乙的起点不变，再把容量改成 6。梨要占四个字节，切在中间得再往后找完整字符，最后只能留下 `BCDE`，最早位置移到 11。

## 原版 DSH 先裁块，再判断本次请求

[`trim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L76-L86) 先按块移除，退到一个块时才使用 [`utf8Tail`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L27-L35)。跟着字节走到 [`lossy`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/ring.ts#L102-L112) 可以看到判定依赖当前读者的起点。把这两个信号混为一谈，正常续读的窗口就会一直提示自己丢了数据。

## 进阶实作　按真实留存更新最早位置

```sh
go run ./cmd/learn -deep 179
go test -overlay=./_deep179/overlay.json -v ./internal/jobs -run '^TestDeep179'
```

在 `_deep179/ring.go` 重建 [`trim`](../go/internal/jobs/ring.go)，用[进阶测试](../go/internal/jobs/deep179_test.go)检查。

[Go 实现](../go/internal/jobs/ring.go)保留累计终点与最早位置，[TS 实现](../ts/jobs-observer.ts)从首块取起点。两者都要用最终保留下来的真实字节数计算。进阶测试先写入一个带梨的长块再二次收缩，核对裁剪后的标记和继续读取的位置。

[178 看两次进度，模型还能读到原文吗](178-watchoffset.md) ← [全书目录](README.md) → [180 进程已经退出，为什么不能立刻缩小缓冲](180-watchbudget.md)
