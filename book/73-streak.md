# 73 连续调用两次，插一条记账操作算打断吗

Agent 读取 `price.go`，更新“正在排查”的任务清单，接着又读取 `price.go`。人看日志会说“你怎么又读了一遍？”如果只比较前后两条记录，程序却会得出每次都不同的结论。

## 第一步　用最少的状态跟踪一次重复

在 `go` 目录运行，先读 [Test73](../go/learn/73_streak_test.go)，再打开 `_work/73_streak.go`。

```sh
go run ./cmd/learn 73
go test -v ./_work -run '^Test73'
```

第 72 章已经帮你认出相同的调用。本章让 `Key` 同时表示工具名和完整参数，`N` 记录这个键连续出现多少次。先把短提示设在第 2 次，详细提示放在第 3 次。

| 收到的事件 | 命中哪条规则 | 处理后的状态 | 提醒 |
| --- | --- | --- | --- |
| read:a 成功 | 第一次 | read:a × 1 | 无 |
| todo 记账 | 忽略 | read:a × 1 | 无 |
| read:a 失败 | 同键 | read:a × 2 | 短提示 |
| wait 失败 | 没成功，例子里还排除了 wait | read:a × 2 | 无 |
| read:a 成功 | 同键 | read:a × 3 | 详细提示 |
| read:a 成功 | 同键 | read:a × 4 | 无 |
| read:b 成功 | 换键 | read:b × 1 | 无 |
| wait 成功 | 重置 | 空 | 无 |

为什么有的失败还要计入？连续读取同一个不存在的路径，每次都收到相同的报错，正是模型该反思的时候。反过来，成功等待意味着外部工作可能发生变化，这时再读一遍有意义。这里给等待工具的重置行为来自配置。

## 第二步　写对四个条件的顺序

先把 `ignored` 放在函数第一行。再让一次 `wait` 同时满足 `ignored` 和 `restart`。成功后上一个键还在，下一次 `read:b` 就会误报。打开[Go 参考实现](../go/learn/73_streak.go)，把判断按下面的顺序排列。

1. 成功，且属于需要重新计数的工具，先清旧状态并返回。
2. 名称被排除，或不在指定的包含范围，保持旧状态直接返回。失败的等待也要继续走这里。
3. 换键就从零起步，接着增加一次。普通失败也走到这里。
4. 严格命中阈值才提醒。第 4 次没有新提醒。这个插件给模型提供线索，不会替 Agent 停下或者吞掉回执。

## 原版 DSH 使用哪些默认值

看原版基础配置的 [`thresholds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/base/cordis.patch.yml#L469-L479)。提醒设在 3、5、8，列出了不打断序列的记账工具和成功时重置的等待工具。独立插件不带这些名称列表。[课程示例](../examples/todo.patch.yml) 把阈值改成 2 和 3，并排除 `todo_write`，便于在短实验里同时看见两种提醒。

[`validateThresholds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L143-L156) 先拒绝重复、空表和小于 2 的值，再从小到大排序。[`wildcardToRegExp`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L123-L126) 和 [`tracked`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L189-L195) 处理名称匹配。[`observe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L205-L224) 只追踪直接调用，避免一次顶层操作因为内部嵌套而重复记账。读到 [`chains.delete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L241-L244) 时留意来源。新用户输入会清掉序列，程序生成的普通提醒不会。

## 进阶实作　先重置再过滤

```sh
go run ./cmd/learn -deep 73
go test -overlay=./_deep73/overlay.json -v ./internal/progress -run '^TestDeep73'
```

[进阶测试](../go/internal/progress/deep73_test.go)

[Go 运行时](../go/internal/progress/repeat.go) 中把阈值换成 2 和 4，加入 `read_*` 的排除规则。让两个完整参数不同但预览相同的读取紧挨着执行，它们仍各算第一次。再将 `wait` 改为成功，观察状态回到零。对照 [TS 的 RepeatChain](../ts/sdk-repetition.ts)，两端都把当前序列放在活跃会话对象里。下一章重启一次，观察哪些是可回放的提醒，哪些只是内存计数。

[72 参数顺序变了，还算同一次工具调用吗](72-keyorder.md) ← [全书目录](README.md) → [74 两种提醒同一步出现，重启后为什么错开了](74-twoclocks.md)
