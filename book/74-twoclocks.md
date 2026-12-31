# 74 两种提醒同一步出现，重启后为什么错开了

前几章有两个计数器。一个数清单写完之后，模型完整回复了几次。另一个数同一个工具带同样的参数连续执行了几次。把两个阈值都设为 2，它们一定同时提醒吗？

先试着写下猜想。临时项目有一份 `price.go`。模型先写入一项待办 `check`，连续读两次这个文件，然后结束本轮。关闭 SDK 进程。另一个进程打开同一会话，模型再连续读两次相同文件。

## 第一步　拼出下一份请求

在 `go` 目录运行，先读 [Test74](../go/learn/74_twoclocks_test.go)，再打开 `_work/74_twoclocks.go`。

```sh
go run ./cmd/learn 74
go test -v ./_work -run '^Test74'
```

`results` 是当前批次的回执，`inbox` 是等到下一步才接收的消息。本题的 `accepted` 表示新的模型步骤获准进入。先写一个只会返回任务提醒的版本，再看它把什么丢掉了。

1. 步骤没有获准就返回空值，不能对外伪造一次已交付的消息。
2. 复制所有工具回执，按现有顺序接上下一步收件箱。两个工具一起执行时，第一条提醒不能插在两条回执之间。
3. 再检查 `todo_write` 是否可用、是否还有未完成任务、回复数是否达到间隔。满足才追加清单快照。`Visible` 可以为假，原因见[第 70 章](70-turnscope.md)。

对照[Go 参考实现](../go/learn/74_twoclocks.go)。练习用短标签让顺序一目了然，真实运行时还要把回执和对应的工具调用标识配对。

## 第二步　顺着原版 DSH 走一次

从返回工具结果的位置往后跟。[`commitReady`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L139-L150) 按模型给出的顺序收取回执。重复调用插件的 [`prependContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L231-L236) 把一条提醒交给下游，[`additionalContexts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L254-L269) 将它收集起来。读 [`next-step`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L570-L584)，整批结束后才把消息放进下一步的收件箱。

等到 [`agent/pre-step`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L289-L307)，当前批次的提醒已经在领取的输入中。清单插件的 [`projectionHandle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L147-L176) 先等其他检查做决定，再确认没有被拒绝、没有取消、工具可调用，最后追加当前清单。两种提醒在这里相遇。

对照 [Go 的结果收集](../go/harness/runtime.go)、[入场顺序](../go/cmd/dsh/sdk_directory.go) 和 [任务提醒](../go/cmd/dsh/sdk_progress.go)。[TS 的步骤提交](../ts/sdk.ts) 走自己的运行时。模型两次调用相同工具时，第一次的结果依然正常交付。

## 进阶实作　用两个进程看七次请求

```sh
go run ./cmd/learn -deep 74
go test -overlay=./_deep74/overlay.json -v ./cmd/dsh -run '^TestDeep74'
```

[进阶测试](../go/cmd/dsh/deep74_test.go)

这次的模型只看当前新增内容。跑通之后可以不带练习覆盖再核对一遍。

```sh
go test -count=1 -v ./cmd/dsh -run '^TestDeep74'
```

| 第几次模型请求 | 当次新增的工具回执和提醒 | 模型随后的动作 | 动作结束后的清单计数 |
| ---: | --- | --- | ---: |
| 1 | 无 | 写 `check` 清单，成功写入会重置 | 0 |
| 2 | plan | 第一次读，调用 a | 1 |
| 3 | a | 第二次读，调用 b | 2 |
| 4 | b、重复提醒、清单提醒 | 回答 done | 1 |
| 5 | 重启后的新输入，没有新提醒 | 第一次读，调用 c | 2 |
| 6 | c、清单提醒 | 第二次读，调用 d | 1 |
| 7 | d、重复提醒 | 回答 done | 2 |

最容易算错的是第 4 行。清单提醒进入日志时归零，随后 **done 也是一条完整的助手消息**。进程结束时，清单计数已经回到 1。新进程从日志里恢复它，连续调用计数却从头开始。于是第 6 行和第 7 行各有一条提醒。最后一行又到达间隔，但没有下一步就不会强制再发一份请求。

把 `taskMessageLocked` 暂时改成在生成文本时就重置，或在 `turn/start` 同时清空两个计数，分别用第 70 章和本章的测试追踪问题。再对照[三端的七次请求](../tests/sdk-todo.mjs)和[复跑步骤](../docs/original-dsh.md#一张清单和两种提醒)。这里用脚本模型固定动作，真实模型看到提醒后是否改变做法是另一个问题。

[73 连续调用两次，插一条记账操作算打断吗](73-streak.md) ← [全书目录](README.md) → [75 分支有历史，为什么没有旧团队的任务板](75-teamflag.md)
