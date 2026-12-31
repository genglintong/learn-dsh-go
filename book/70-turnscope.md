# 70 新回合面板空了，提醒为什么还记得上次的任务

你让 Agent 检查定价逻辑。它留下“还要跑测试”的任务，说完本回合的最后一句话。你又发了一条消息，面板空了。此时测试还没跑，过一会儿模型竟然收到“记得更新清单”。它从哪里找回了那句话？

## 一份事件流，两个读者

在 `go` 目录运行，先读 [Test70](../go/learn/70_turnscope_test.go)，再打开 `_work/70_turnscope.go`。

```sh
go run ./cmd/learn 70
go test -v ./_work -run '^Test70'
```

把事件当作依时间排序的一列事实。每次从旧状态和一个新事实计算新状态，这叫**投影**。可以把它想成从同一张订单流水表分别算“本次购物车”和“待履约订单”。原版 DSH 为了不同的用途，对同一条 `todo/write` 维护了两个结果。

打开 `TodoClock`。练习把清单简化成两个布尔值，再加一个计数。令提醒间隔为 2，手算下面几行。

| 刚发生的事 | Visible 有本轮清单 | Open 留着未完成工作 | Replies |
| --- | --- | --- | ---: |
| 写入一份未完成清单 | 有 | 有 | 0 |
| 发回工具结果 | 有 | 有 | 0 |
| 模型说完本轮最后一句话 | 有 | 有 | 1 |
| 新回合开始 | 无 | 有 | 1 |
| 新的用户输入进入历史 | 无 | 有 | 1 |
| 模型提出读取两个文件 | 无 | 有 | 2 |
| 下一步写入任务提醒 | 无 | 有 | 0 |

先让 `turn/start` 返回零值。测试到第四行会失败。把它缩小到只改 `Visible`，再让 `assistant/message` 仅在还有未完成任务时加一。一份助手消息无论包含几个工具请求，只加一。模型一次失败的尝试和工具回执都不会让这个计数增加。

## 为什么要等提醒真正写入

看[Go 参考实现](../go/learn/70_turnscope.go)的 `Advance`。到期只代表可以生成提醒，**读取到期状态不能改变它**。设想你在检查是否需要提醒时就清零了，下一步却被撤销了。模型没收到提示，账本却说送达过。

[Go 运行时](../go/internal/progress/schedule.go) 的 `Due` 可以连续读两遍。只有带 `source.kind=todo-reminder` 的 `user/message` 落到日志，或者重新写整张清单，计数才归零。哪怕新表逐字不变，也代表代理重新确认了这份工作。

## 原版 DSH 怎么让这两份状态互不干扰

- 先读 [`todosProjectionSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L143-L146) 和 [`turn/start`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L161-L172)。开始新回合时状态为 `null`，主动清空则是 `[]`。结束回合本身不会抹掉面板。
- 顺着 [`installTodoReminder`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L251-L254) 进入 [`unfinishedTodos`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L114-L130)。如果还有任何一项未完成，保留整份列表。下一章取上下文时还用得上紧挨着的已完成任务。
- 再读 [`assistantMessagesSinceAnchor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L131-L143)。用户的新问题、当前回合编号、工具成功与否都没有出现在这个加一的条件里。

[Go 写入后应用事件](../go/cmd/dsh/sdk_session.go) 和[重启恢复](../go/cmd/dsh/sdk_recover.go) 共用 `Tasks.Apply`。[TS 的 TaskSnapshot](../ts/sdk-todo.ts) 也按顺序吃同一份事件。课程端通过事件和测试检查面板状态，完整原版 GUI 另有自己的展示层。

## 进阶实作　从事件重建两份状态

```sh
go run ./cmd/learn -deep 70
go test -overlay=./_deep70/overlay.json -v ./internal/progress -run '^TestDeep70'
```

[进阶测试](../go/internal/progress/deep70_test.go)

把布尔值还原为真实切片。调试时看 `state.Visible != nil` 和 `state.Open != nil`，再打印 `state.Since`。试着把所有 `user/message` 都当作任务提醒，测试会在重复调用提醒那一行发现计数被提前清零。修好后追加 `{"todos":[]}`，确认 `Visible` 是空切片、`Open` 为空值，后续再有助手回复也不会提醒。

[69 改完最后一项，为什么要重发整张任务清单](69-checklist.md) ← [全书目录](README.md) → [71 任务清单太长，提醒先保留哪几行](71-excerpt.md)
