# 79 翻到第二页，为什么又看到同一张任务卡

上一页最后一条是第 4 张卡。你带着返回的游标 2，怎么又读到了第 4 张？先别修游标，检查一遍到底在哪个列表上数了两行。

## 第一步　同时保留原编号和匹配次序

在 `go` 目录运行

```sh
go run ./cmd/learn 79
go test -v ./_work -run '^Test79'
```

在 `_work/79_taskpage.go` 补全 `ReadyPage`。先读[用例](../go/learn/79_taskpage_test.go)，再对照[参考实现](../go/learn/79_taskpage.go)。

把新的查询条件设为 `ready=true`。按创建顺序逐行处理，暂时不要排序。

| 原编号 | 现状 | 符合条件的次序 |
| --- | --- | --- |
| 1 | 正在做 | 跳过 |
| 2 | 待办，没有阻碍 | 1 |
| 3 | 已删除 | 跳过 |
| 4 | 待办，没有阻碍 | 2 |
| 5 | 待办，仍在等前置 | 跳过 |
| 6 | 待办，没有阻碍 | 3 |

每页两条。第一页返回 `[2 4]`，下一个偏移量是 2。若先从原切片跳过两条再筛选，将从第 3 行开始，结果变成 `[4 6]`。先过滤，跳过前两条匹配的结果，才能得到 `[6]`。

## 第二步　看见多余的那一条再宣布还有下一页

写下你准备维护的两个数字。循环里的 `i+1` 是原编号，`matched` 只统计已经跳过和已经收下的命中项。遇到未就绪时直接 `continue`，两个数字不会一起增长。

现在让页长恰好等于 3。收到第三张合适的卡时，程序还不知道后面有没有第四张。继续走到切片末尾，返回 `[2 4 6]` 和终止标志 0。如果在页已满后又见到一张符合的卡，立刻返回之前的计数作为下页起点，不要把这张额外的卡消费掉。

## 第三步　原版 DSH 怎样让查询和展示各做一件事

从 [`list`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L103-L108) 取出当前任务的视图，保留顺序，排除删除项。再看 [`unowned`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/tool-agent-team/src/index.ts#L181-L194) 一带，条件全部满足的卡才进入结果。原版先建过滤后的切片再切页，判定 [`nextCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/tool-agent-team/src/index.ts#L195-L199) 只需要一次长度比较。练习少建一份切片，靠多读一条来获得同样的信息。

工具最后用 [`withOwnerName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/tool-agent-team/src/index.ts#L107-L108) 转换身份。负责人的内部会话标识用于判断同一个人，对外返回工具可读的名字。进阶测试里的 `price` 和底层成员编号表示同一个执行者。

## 进阶实作　按真实成员筛选再分页

```sh
go run ./cmd/learn -deep 79
go test -overlay=./_deep79/overlay.json -v ./internal/team -run '^TestDeep79'
```

在 `_deep79/execute.go` 重建 [`list`](../go/internal/team/execute.go)，用[进阶测试](../go/internal/team/deep79_test.go)检查。

在 [Go 的 list](../go/internal/team/execute.go) 和 [TypeScript 的 list](../ts/team-board.ts) 里追踪两次查询。第一次只提供 `owner=price`。第二次额外提供 `unowned=false`。它们听上去意思相容，协议却禁止一起提供两个条件。Go 用 `value, ok := args["unowned"].(bool)` 区分缺省和明确的假值。在真正的最后一页，JSON 中会省略 `nextCursor`。

再做一次纸上实验。取完第一页，另一个成员认领了第 2 张卡。匹配列表变成 `[4 6]`，偏移量 2 现在已经到了末尾。游标只表示当前查询的偏移量，无法固定之前的快照。若要选取下一项工作，应重新查询可用任务，提交时仍带上该卡版本。

[78 两张卡都要写同一个目录，会拦住谁](78-scopes.md) ← [全书目录](README.md) → [80 两个孩子抢一张卡，锁到底放在哪里](80-shared.md)
