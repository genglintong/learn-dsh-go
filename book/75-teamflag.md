# 75 分支有历史，为什么没有旧团队的任务板

第 69 章里，模型用一份清单记下“查单价”和“核库存”。现在主会话 `desk` 把这两件事交给两个独立运行的成员。要是他们都读到空清单，再各自替换整表，最后一次写入就会抹掉对方的工作。

先把纸上的清单拆成一张张有编号的任务卡。动手之前要回答更早的问题。另开一个会话，把刚才的讨论复制过去，新会话是不是也能改这些卡？

## 第一步　从两种打开方式找出状态的主人

在纸上画三个方框。第一个是主会话 `desk`，第二个是它在线委派的 `price`，第三个是用旧讨论作为开头的独立会话 `other`。在前两个之间画一条指向 `desk` 的线，表示运行中的父子关系。在第三个框内写下“曾经看过 desk 的记录”。

让 `desk` 开启任务板并创建 `task-1`。在线子任务通过委派关系回到 `desk`，可以参与同一张卡。独立会话可以读到副本里的讨论，创建任务时却应该从自己那张板的第一个编号开始。依据聊天内容猜负责人会把这两个情形混在一起。

在 `go` 目录运行

```sh
go run ./cmd/learn 75
go test -v ./_work -run '^Test75'
```

在 `_work/75_teamflag.go` 补全 `BoardChoice`。先读[用例](../go/learn/75_teamflag_test.go)，再对照[参考实现](../go/learn/75_teamflag.go)。

## 第二步　区分关闭和从没选过

先只拿一个 `bool` 存结果。遍历到明确的 `off` 就设为假，再遇到一张属于本团队的旧卡时该怎么办？历史里有一类老会话只有卡，没有开关。为了让它们还能用，需要自动启用。刚才明确关闭的情况又必须保持关闭。只用一个假值无法表达这两件事。

给程序增加 `selected`，表示有没有足够的历史证据。可以对照以下四次运行。每行都从空状态开始。

| 进入方式 | 当前团队可用的证据 | 默认开启 | 现在启用 | 需要补写 |
| --- | --- | --- | --- | --- |
| 首次启动 | 无 | 是 | 是 | 是 |
| 恢复会话 | 无 | 是 | 否 | 否 |
| 恢复会话 | 有自己的一张旧卡 | 否 | 是 | 否 |
| 首次启动 | 明确关闭，随后看到一张旧卡 | 是 | 否 | 否 |

先跳过 `inherited` 条继承记录，遇到本地明确选择就覆盖两个变量。见到卡时，只有所属团队相同且尚未选定才接受。遍历完成再决定能否套用安装时的默认值。把“重开不套默认”改成首次启动，预测哪两个返回值会一起改变。

## 第三步　对照原版 DSH 的三处判断

1. 在 [`inheritedEventCount`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/projection.ts#L104-L116) 看两个不同的证据。模式事件按继承范围排除，任务事件按 `teamId` 筛选。练习把可信的本地记录抽成一个切片，原版还得先验证持久化的数据。
2. 在 [`applyTask`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/projection.ts#L130-L149) 找到 `enabled ?? true`。这里的空值合并只填补“没选过”。若改成逻辑或，已经保存的 `false` 就丢失了。
3. 跟着 [`defaultEnabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/index.ts#L79-L85) 追到新建根的回调，再看 [`team:policy`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/tool-agent-team/src/index.ts#L119-L135)。开关既决定系统提示里有没有团队说明，也决定工具目录里有没有四个任务工具。原版可以在运行中改变开关并刷新成员，课程 SDK 当前由启动配置和历史决定。

## 进阶实作　识别当前根的选择

```sh
go run ./cmd/learn -deep 75
go test -overlay=./_deep75/overlay.json -v ./internal/team -run '^TestDeep75'
```

在 `_deep75/projection.go` 重建 [`Replay`](../go/internal/team/projection.go)，用[进阶测试](../go/internal/team/deep75_test.go)检查。

[Go 的启动入口](../go/cmd/dsh/sdk_team.go)先定位继承结束标记，再把本地事件送进 `Board.Replay`。[TypeScript 的 TeamBoard.open](../ts/team-board.ts)保留没有选择的状态，再由 `restore` 处理卡片。两端都只在新根确实需要默认值时追加 `team/mode`。看[这份配置](../examples/team.patch.yml)时区分管理任务板的插件和向模型公开工具的插件。

把自己当作下一次启动的进程。先接受 `task-7` 的第 1 版，下一张新卡应从 8 开始。收到第 2 版后再收到第 4 版，不能断言中间的负责人是谁。保留第一次错误，后到的第 3 版也不能自动消掉它。测试会核对旧卡仍停在第 2 版。再把同样的第 1 版交给另一个根，确认它的下一个编号仍是 1。

这里对损坏历史只处理任务板这一部分。普通会话仍可恢复，板上的新操作需要先解决数据错误。

[74 两种提醒同一步出现，重启后为什么错开了](74-twoclocks.md) ← [全书目录](README.md) → [76 两个成员同时认领，会看到哪一种失败](76-claim.md)
