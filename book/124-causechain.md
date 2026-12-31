# 124 被谁替换和被谁引用是两种问题

## 搜到了旧报价，谁把它拿走了

上一章只看到 `[5,3]`。用户记得自己说过 blue。假如只在当前屏幕里找，会得出「没说过」的错误结论。用上一章的六行日志做一次追查，在 `go` 目录运行。

```sh
go run ./cmd/query --demo <<'END'
{"method":"searchEvents","params":{"sessionId":"alpha","query":"blue"}}
{"method":"traceEvent","params":{"sessionId":"alpha","seq":0}}
{"method":"traceEvent","params":{"sessionId":"alpha","seq":5}}
{"method":"readEvent","params":{"sessionId":"alpha","seq":0,"before":1,"after":2}}
END
```

命中第 0 行，显示状态为 `shadowed`。最后一个窗口按物理序号裁到 0–2。它能展示那次替换前后的事实，屏幕排序不参与计算。

在 `go` 目录运行

```sh
go run ./cmd/learn 124
go test -v ./_work -run '^Test124'
```

在 `_work/124_causechain.go` 补全 `FollowReplacements`。先读[用例](../go/learn/124_causechain_test.go)，再对照[参考实现](../go/learn/124_causechain.go)。

## 同一张图里要画两种箭头

1. 画实线，把 0 指向 2，把 2 指向 5。一次替换的受害者在旧屏幕上只能消失一次，因此实线的后继可以用 `map[int]int`。从 0 走出去，第一跳是 2，完整链是 `[2,5]`。
2. 另画虚线记录直接引用。第 5 行的 `sourceEventSeqs` 只有 2，不能自动把 0 添进去。查 0 的直接派生项得到 `[2]`。在进阶测试中额外加一条只引用 0 的边，派生项变多，替换链不变。
3. 暂时写入 `next[5] = 0`。零既是合法行号，也是 Go 读取不存在键时得到的零值。请用 `value, ok` 区分，再拒绝指向过去的替换，避免绕圈。真实折叠只会让新行替换更早的行。

## 原版 DSH 怎么避免把转引当作原文

[`analyzeEventLog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L181-L218) 先为被遮住的每个节点记一条直接替换，[`traceEvent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L71-L92) 按那张表追到终点。接着只看 [`derivedEventSeqs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L93-L109) 的条件，逐条寻找显式包含目标序号的来源列表。两处循环回答的问题不同。

[Go 的 Projection.Trace](../go/internal/sessionquery/projection.go) 和 [TS 的 Projection.trace](../ts/query-projection.ts) 在折叠时就为引用建立反向表，用额外空间换取后续查找速度。原版这里在追踪时才扫同一份日志。两种做法都应保留原始序号，不能用当前屏幕的下标代替。

## 进阶实作　查出第一跳和完整替换链

```sh
go run ./cmd/learn -deep 124
go test -overlay=./_deep124/overlay.json -v ./internal/sessionquery -run '^TestDeep124'
```

在 `_deep124/projection.go` 重建 [`Trace`](../go/internal/sessionquery/projection.go)，用[进阶测试](../go/internal/sessionquery/deep124_test.go)检查。

对最终行 5 查询。应当缺少 `replacedBy`，替换链为空数组，直接来源仍然是 2。把空数组改成 `nil` 并观察 JSON，为什么前端直接遍历时会有差别？

[123 为什么序号五排在序号三前面](123-surfaceorder.md) ← [全书目录](README.md) → [125 哪些内容应该进入检索文档](125-extracttext.md)
