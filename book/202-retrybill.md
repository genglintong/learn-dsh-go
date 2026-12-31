# 202 重开后再报一次用量，账单加多少

## 一次模型请求报了两次数

回想第 198 章，已经应用过的价格不能重复加。模型用量还有另一种情况。同一次尝试途中报告了 7 个输入 token，结束时用更准确的 8 覆盖它。两次报告落在不同的事件序号，光检查重复序号阻止不了重复计费。

设更早的总量是 10。第一次结算后累计为 17，程序恰好重启。只保存 17 会怎样？看见新的 8 就往上加，读数变成 25，实际只用了 18。必须知道上次的 7 属于哪一步，才能在修订时减回去。

在 `go` 目录运行

```sh
go run ./cmd/learn 202
go test -v ./_work -run '^Test202'
```

在 `_work/202_retrybill.go` 补全 `AccountSettlement`。先读[用例](../go/learn/202_retrybill_test.go)，再对照[参考实现](../go/learn/202_retrybill.go)。

## 用一次重试反驳过度简化

| 新事件 | 能否冲回上笔 7 | 累计 |
| --- | --- | --- |
| 同回合同步骤更新为 8 | 能 | 17 − 7 + 8 = 18 |
| 同一步先出现重试开始，再报 8 | 不能 | 17 + 8 = 25 |
| 换到下一步，报 8 | 不能 | 17 + 8 = 25 |

上表只算输入 token，用量指计数，未涉及模型报价。真实实现为未缓存输入、输出、缓存读取和缓存写入分开记账。恢复时还要保存上一次的回合、步骤和这四个数。

## 原版 DSH 为什么有内部值和对外值

[`tokenUsageStateSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L56-L65) 同时保留 `totals` 和 `last`。[`tokenUsageProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L111-L144) 遇到对应步骤的重试开始就清掉替换关系，保留已有累计值。[`addReplacing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L30-L55) 分桶处理旧值和新值。给调用方展示的只是累计值。

## 进阶实作　从上次结算恢复用量

```sh
go run ./cmd/learn -deep 202
go test -overlay=./_deep202/overlay.json -v ./harness -run '^TestDeep202'
```

在 `_deep202/session_usage_checkpoint.go` 重建 [`Projection`](../go/harness/session_usage_checkpoint.go)，用[进阶测试](../go/harness/deep202_test.go)检查。

在 [Go 的 Apply](../go/harness/session_usage.go) 追踪 `matches`，对照 [TS 的用量投影](../ts/session-usage.ts)。进阶用例从同一检查点恢复两个实例，随后故意改写交进来的检查点。如果恢复实例也跟着变，说明共享了可写指针。把上次结算复制成新值再放入实例，可以让两条后续路径独立发展。

[201 重开后没有新提问，进度为何加一](201-resumemark.md) ← [全书目录](README.md) → [203 提示只改一段，重开后怎么接上](203-sectionstate.md)
