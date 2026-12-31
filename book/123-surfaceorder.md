# 123 为什么序号五排在序号三前面

## 先猜最后一句是哪一句

上一章沿父指针找会话。这次只读一个会话内部的日志。物理行从 0 递增，找最后一条显示内容时，能不能直接从文件末尾向前读？

```sh
go run ./cmd/query --demo <<'END'
{"method":"listEvents","params":{"sessionId":"alpha"}}
{"method":"readSurface","params":{"sessionId":"alpha"}}
END
```

在 `go` 目录运行。先看 `seq`，再看 `surface`。原始目录是 0 到 5，返回屏幕只有两行，顺序为 `[5,3]`。`capturedThroughSeq` 为 5，表示读过的最后一条物理行。屏幕末尾那行却是 3。

在 `go` 目录运行

```sh
go run ./cmd/learn 123
go test -v ./_work -run '^Test123'
```

在 `_work/123_surfaceorder.go` 补全 `ReplaceSpan`。先读[用例](../go/learn/123_surfaceorder_test.go)，再对照[参考实现](../go/learn/123_surfaceorder.go)。

## 用两列纸片自己折叠

左列按原样追加，右列可以替换。日志的「表面」就是右列当前可见的节点。这里用短文本来代替一次昂贵的摘要生成。

| 写到哪行 | 本次变化 | 右列序号 |
| --- | --- | --- |
| 0 | 追加 blue apple apple | 0 |
| 1 | 种子结束标记，留在日志中 | 0 |
| 2 | green apple 替换 0 | 2 |
| 3 | 追加 small apple | 2，3 |
| 4 | 写一条待办，留在日志中 | 2，3 |
| 5 | apple 替换 2 | 5，3 |

再加一个尾节点 7，动手把 5 到 3 换成 9。用比较数字大小的方法会误拒绝。先分别查出下标 0 和 1，再核对来源里同时有 3、5，最后拼出 `[9,7]`。删掉来源里的 3 试一次，拒绝后输入切片必须仍是 `[5,3,7]`。

## 读原版 DSH 的三个坐标

[`replacementRange`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/surface.ts#L423-L442) 在当前节点列表里找两个下标。[`assertSourceEventReferences`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/surface.ts#L339-L373) 检查的是物理行有没有被完整引用。[`currentSurfaceEvents`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L46-L61) 最后才按右列次序回原档取正文。原版还会保护系统消息等特殊位置。这里先把一般替换练熟，不把所有特殊位置看作可替换。

[Go 的 Fold](../go/internal/sessionquery/projection.go) 把屏幕顺序放进 `Nodes`。对照 [TS 的 Projection](../ts/query-projection.ts)，不要把排序当作「修正」结果的办法。读取物理事件的另一个入口 `readEvent` 不经过这一步重排。

## 进阶实作　把压缩的引用区间还原成物理行

```sh
go run ./cmd/learn -deep 123
go test -overlay=./_deep123/overlay.json -v ./internal/sessionquery -run '^TestDeep123'
```

在 `_deep123/projection.go` 重建 [`expand`](../go/internal/sessionquery/projection.go)，用[进阶测试](../go/internal/sessionquery/deep123_test.go)检查。

输入 `[0,[2,4],6]`，在第 7 行前应该展开成 `[0,2,3,4,6]`。把右端 4 改成 7 就引用了自己，必须在展开时停止。再把结果传回去一次，确保查询不会因第二次观察而改变。

[122 沿父指针找到会话的来处](122-familytrace.md) ← [全书目录](README.md) → [124 被谁替换和被谁引用是两种问题](124-causechain.md)
