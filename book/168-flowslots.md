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

## 进阶实作　计算当前能容纳的子任务数

```sh
go run ./cmd/learn -deep 168
go test -overlay=./_deep168/overlay.json -v ./internal/workflow -run '^TestDeep168'
```

在 `_deep168/config.go` 重建 [`Slots`](../go/internal/workflow/config.go)，用[进阶测试](../go/internal/workflow/deep168_test.go)检查。

读 [Go 的 Drive](../go/internal/workflow/engine.go) 时找 `queue`、`live` 和 `replies`。主循环持有前两个容器，等待孩子的协程只往通道发答复。对照 [TS 的 ActiveRun](../ts/workflow.ts)，它维护待启动列表与进行中承诺。Go 的自动值取 `GOMAXPROCS`，原版取系统可用并行度，机器配置受限时两者未必一样。要逐项比较次序，就在补丁里明确设置相同的并发数。

[167 同一段结果为什么有三种长度](167-flowclip.md) ← [全书目录](README.md) → [169 拒绝一次请求，会用掉最后的名额吗](169-flowquota.md)
