# 445 恢复以后怎么知道上次提醒的时间

店铺在第 12 秒把当前时间交给模型，第 18 秒工具才返回。此时进程退出。重新打开会话，应该记住 12 还是 18？

两个时间都有用。下一次是否需要重新报时，要看上一次报时的时刻。下一轮开头想说明与上一条可见消息相隔多久，要看工具结果。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 445
go test -v ./_work -run '^Test445'
```

打开 `_work/445_apptime.go`，补全 `WatchDeskClock`。先读[测试输入和预期](../go/learn/445_apptime_test.go)，再核对[参考实现](../go/learn/445_apptime.go)。

## 把事件序列折叠成三个整数

这里的投影是一个可以从历史重新算出的结构体。基础题用从 1 开始计数的秒，0 表示还没采样。真实事件使用毫秒。

| 已读到 | Message | Sample | InTurn |
| --- | --- | --- | --- |
| 用户发问 11 | 11 | 0 | 0 |
| 时间提示 12 | 12 | 12 | 12 |
| 工具完成 18 | 18 | 12 | 12 |
| 请求头 19 | 18 | 12 | 12 |
| 回合结束 20 | 18 | 12 | 0 |

先按表格写出事件分支。让函数只依赖旧状态和新事件。不要在里面读 `time.Now()`，因为重放发生在未来，原记录的时间已经确定。

## 用反例检查实现

先把时间都合并为 `last`。工具每隔几秒返回一次，这个字段不断向前移动，十分钟提醒可能一直等不到。分开三个字段后，再把日志从每一个可能的位置切开。用前半段得到的状态继续跑后半段，必须和从头跑一次完全相同。

这个等式比“重启没有报错”更有价值。它直接检查恢复后的状态是否还能作出相同决定。

## 原版 DSH 怎样处理这一步

- [`lastTurnInjectionTime`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/time-context/src/index.ts#L143-L159)　观察跨轮状态、当前轮和已进入会话的时区在回合切换时哪些被保留。
- [`lastInjectionTime`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/time-context/src/index.ts#L160-L175)　原版把时间快照保存为带特定来源的 user/message，普通用户输入不能冒充时间提醒。
- [`lastMessageTime`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/time-context/src/index.ts#L176-L180)　最后一次消息可能来自助手或工具。跟着三个字段逐一判断，工具结果会推迟下一次时间提示吗？

原版把处理函数注册到会话投影服务，Go 通过 `sdkClock.observe` 消费正在提交和恢复时读到的同种事件，TS 的 `RequestClock.observe` 做同样的事。三者都把时间提示作为有来源的用户消息。不能只在标准输出打印一行时间，否则历史里没有可供恢复的事实。

## 进阶实作　恢复以后怎么知道上次提醒的时间

```sh
go run ./cmd/learn -deep 445
go test -overlay=./_deep445/overlay.json -v ./cmd/dsh -run '^TestDeep445'
```

编辑 `_deep445/sdk_clock.go` 中的 `observe`。检查[进阶断言](../go/cmd/dsh/deep445_test.go)，再对照 [Go 运行时](../go/cmd/dsh/sdk_clock.go)和 [TypeScript 的 `observe`](../ts/sdk-clock.ts)。

在 [恢复入口](../go/cmd/dsh/sdk_recover.go)和[新事件入口](../go/cmd/dsh/sdk_session.go)分别搜 `clock.observe`。确认两条路径进入同一函数。进阶测试另查一个状态，用户报告的浏览器时区只属于当前回合，新回合开始时应清空，避免沿用前一位操作员的地点。

[444 推荐关掉以后还能打开办公技能吗](444-appskills.md) ← [全书目录](README.md) → [446 两位操作员说的明早是同一个时间吗](446-appzone.md)
