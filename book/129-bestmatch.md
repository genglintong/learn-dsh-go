# 129 同一会话命中了五条该展示哪条

## 旧报价怎么排在现价之前

`alpha` 只有六条事件，搜 apple 却命中五条。想显示「哪些会话谈过苹果」时，五行都显示为 alpha 没有意义。直接取最新一条也会错过出现两次的那句原话。

在 `go` 目录对同一个查询按顺序加约束。

```sh
go run ./cmd/query --demo <<'END'
{"method":"searchEvents","params":{"sessionId":"alpha","query":"apple"}}
{"method":"searchSessions","params":{"query":"apple"}}
{"method":"searchEvents","params":{"sessionId":"alpha","query":"apple","filters":[{"kind":"surface","values":["current"]}]}}
END
```

先抄下命中序号。你应看到 `[0,5,3,2,4]`、一行 `bestMatch.seq = 0`、`[5,3]`。第一次的 0 来自旧消息，第二次用它代表这一整个会话，第三次根本不让它参加排序。

在 `go` 目录运行

```sh
go run ./cmd/learn 129
go test -v ./_work -run '^Test129'
```

在 `_work/129_bestmatch.go` 补全 `BestDocuments`。先读[用例](../go/learn/129_bestmatch_test.go)，再对照[参考实现](../go/learn/129_bestmatch.go)。

## 先把每一种平局拆开

1. 先只比命中次数。第 0 行的 blue apple apple 出现两次，其他各一次。然后看完整文档的长度，一次命中中只有 apple 的第 5 行优先。这里不能使用已经截短的片段长度。
2. 给 beta 一条同样短的命中，时间设为 16，晚于 alpha 的 15。只看可见内容时 beta 先出场。把时间也改成 15，按标识升序，所以 alpha 先出场。同会话还打平才让较大的序号在前。
3. 如今顺序已经确定，用 `seen` 记下出现过的会话，每组只取第一条。若先截前两条再分组，会出现前两名都来自 alpha，明明还有 beta 却交不满一页的情况。

## 原版 DSH 在哪里选第一名

[`selectedDocumentsSql`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L798-L831) 为两个来源构造候选。[`_querySessions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L648-L683) 先筛选，再用 `ROW_NUMBER` 按会话分组，留下行号为 1 的代表，再对这些代表排序和分页。[`_eventHit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L754-L765) 把结果转换成元数据和摘要。

[Go 的 rank](../go/internal/sessionquery/search.go) 和 [TS 的 ranked](../ts/query-index.ts) 先在内存中排序后去重。用这五个候选可以逐步看清每一次比较。数据变大后，原版把排序、分组和分页都交给 SQL 的好处才会明显。

## 进阶实作　先排序再取每个会话的第一条

```sh
go run ./cmd/learn -deep 129
go test -overlay=./_deep129/overlay.json -v ./internal/sessionquery -run '^TestDeep129'
```

在 `_deep129/search.go` 重建 [`rank`](../go/internal/sessionquery/search.go)，用[进阶测试](../go/internal/sessionquery/deep129_test.go)检查。

把按时间比较的分支提前到长度之前。运行测试，观察哪两行发生对调。再恢复排序，却把 `group` 一律当成真。跨会话列表仍然漂亮，单会话搜索却只剩一条。两种入口需要各自的断言。

[128 怎样留下命中词和两侧的上下文](128-hitwindow.md) ← [全书目录](README.md) → [130 翻到下一页之前究竟发生了什么](130-pagebound.md)
