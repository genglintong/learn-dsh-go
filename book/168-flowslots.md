# 168 只有两个空位，第三个子任务去哪等

## 同时能跑几个，一共能跑几个

今天有三件商品要问价，只有两个接待位置。第一件迟迟没有消息，第二件已经完成。第三件应该立刻补进第二个空位。如果每完成一件就永久减掉一个名额，第三件永远没有机会工作。先实现限制同时占用的数量，下一章再限制一生总共能启动多少次。

在 `go` 目录运行

```sh
go run ./cmd/learn 168
go test -v ./_work -run '^Test168'
```

在 `_work/168_flowslots.go` 补全 `AgentSlots`。先读[用例](../go/learn/168_flowslots_test.go)，再对照[参考实现](../go/learn/168_flowslots.go)。

## 让第三件排一次队

1. 在练习里令可用并行度为 8，手动值为 0。原版默认给宿主保留两份处理能力，余下 6 个位置。再试 1 和 32，分别得到 1 和 16。自动算法不能让所有工作都失去启动机会。
2. 把手动值改成 2。画一张表，第一行的活跃列表是 `[1,2]`，队列为 `[3]`。收到 2 的完成事件，先删掉 2，再从队首取 3。活跃列表变成 `[1,3]`。
3. 保持手动值为 2，把机器并行度换成 32。结果仍是 2。配置中的正整数是一项明确选择。另一个容易混淆的上限是子会话服务允许激活多少成员，它也可能独立拒绝新请求。

## 原版 DSH 什么时候等待

[`availableParallelism`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/index.ts#L142-L150) 出现在运行开始时。进入 [`acquireSlot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L141-L152) 时，拿不到位置的调用把自己的恢复函数排队。[`releaseSlot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L154-L159) 从队首唤醒下一位。对初学者来说，可以将恢复函数理解成写着“轮到我时从这一行继续”的便条。

## 谁来叫停正在等待的任务

`hold` 会一直等到收到取消信号。`stop` 只要启动，就会发出这个信号。先假设只有一个位置，按顺序画出两次请求。

1. `hold` 进入 `live`，占满唯一的位置。`stop` 留在 `queue`。
2. `hold` 收到取消才会退出。`stop` 却要等 `hold` 退出，才能开始执行。就算再等一分钟，这两行状态也不会变。
3. 让父级在 `hold` 开始等待时取消。此时只有 `hold` 需要收尾。队列里的 `stop` 从未启动，不能替它多记一次结束。

回到 `go` 目录。在[测试](../go/internal/workflow/engine_test.go)中找到 `TestWorkflowChildDrain`，先猜两组各会收到几条 `agent-end`，再运行下面的命令。

```sh
GOMAXPROCS=3 go test -v -count=1 ./internal/workflow -run '^Test(Deep168Slots|WorkflowChildDrain)$'
```

| 用例 | 取消从哪里来 | 退出时能核对什么 |
| --- | --- | --- |
| `slots=1` | `hold` 进入等待后，测试调用父级的 `cancel` | 只启动 `hold`。一次等待结束，一条 `cancelled` |
| `slots=2` | `stop` 获得第二个位置，启动时调用 `cancel` | 两次等待都结束，两条 `cancelled`。不依赖结束顺序 |

把命令里的 3 改成 4。自动计算的名额从 1 变成 2，两个取消用例的结果却应保持不变。原因是 [`Config.Slots`](../go/internal/workflow/config.go) 在手动值为 0 时才参考机器，而两个实验各自指定了名额。旧测试依赖默认值，只有一个位置时就卡住了。测试还会核对 `context.Canceled`。如果靠三秒的保护时限才退出，得到的是 `context.DeadlineExceeded`，即使返回的状态同样叫 `cancelled` 也要判失败。

对照上面的原版 `acquireSlot`，找出排队时保存的函数。接着到[第 170 章的原版收尾路径](170-flowlane.md#原版-dsh-怎样安排等待)找 `controller.abort` 和等待中的任务。Go 用 `childWG.Wait()` 等待已启动的孩子，课程 [TS](../ts/workflow.ts) 在 `finally` 里调用 `Promise.allSettled(active.values())`，等每个已经开始的任务返回或报错。这两组取消用例直接运行的是 Go 引擎。

再看一条三端都能观察的证据。打开[工作流契约](../tests/sdk-workflow.mjs)，找 `enforces one concurrent slot`。同时只能接待一个孩子，整轮最多接待两个。把第一个孩子的开始和结束都记为 1，第二个都记为 2。原版 DSH、Go 和 TS 记录的顺序都是 `[1, 1, 2, 2]`。第三个到来时位置明明空着，为什么得到 `AGENT_CAP`？带着这张纸去下一章。

## 进阶实作　计算当前能容纳的子任务数

```sh
go run ./cmd/learn -deep 168
go test -overlay=./_deep168/overlay.json -v ./internal/workflow -run '^TestDeep168'
```

在 `_deep168/config.go` 重建 [`Slots`](../go/internal/workflow/config.go)，用[进阶测试](../go/internal/workflow/deep168_test.go)检查。

读 [Go 的 Drive](../go/internal/workflow/engine.go) 时找 `queue`、`live` 和 `replies`。主循环持有前两个容器，等待孩子的协程只往通道发答复。对照 [TS 的 ActiveRun](../ts/workflow.ts)，它维护待启动列表与进行中承诺。Go 的自动值取 `GOMAXPROCS`，原版取系统可用并行度，机器配置受限时两者未必一样。要逐项比较次序，就在补丁里明确设置相同的并发数。

[167 同一段结果为什么有三种长度](167-flowclip.md) ← [全书目录](README.md) → [169 拒绝一次请求，会用掉最后的名额吗](169-flowquota.md)
