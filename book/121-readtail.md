# 121 进程退出后查询能补写日志吗

## 一行工具回执能不能凭空出现

让报价助手读文件。模型说「请调用 read」，进程就退出。另一次，进程把工具启动写进日志，没来得及写结果就退出。这两份文件最后都没有答案。假如换成「发放一次优惠券」，第二种情况能直接重试吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 121
go test -v ./_work -run '^Test121'
```

在 `_work/121_readtail.go` 补全 `ClosingEvents`。先读[用例](../go/learn/121_readtail_test.go)，再对照[参考实现](../go/learn/121_readtail.go)。

## 先用纸笔关掉一个尚未结束的步骤

| 物理序号 | 先看到的事件 | 查询时留下的事实 |
| --- | --- | --- |
| 0 | `turn/start` | 回合 1 还开着 |
| 1 | `step/start` | 回合 1 的第 1 步还开着 |
| 2 | `user/message` | 这一步收到用户提问 |
| 3 | `assistant/message` | 宣告调用 read，登记一个待回答的标识 |
| 4 | 可选的 `tool/call` | 若存在，工具已经记为启动 |

1. 先截在 3。读完后一条没有启动凭据的请求得到 `TOOL_NOT_STARTED`。新行的序号是 4，后面再接 `step/end` 和 `turn/end`。
2. 恢复第 4 行再读。合成的结果变为第 5 行，直接来源指回 4，错误变成 `TOOL_OUTCOME_UNKNOWN`。发生过外部写入的可能性仍在，恢复器不能再执行一次工具来填空。
3. 让原写入者仍然在线。此时连一条结束事件也不能添加，调用可能马上就会完成。进阶测试还会让下一行只写出半个 JSON，观察为什么最后一个换行符重要。

## 原版 DSH 在何时结束回合

[`SessionLogScanner`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/format.ts#L388-L408) 分开记录输入长度和连续有效前缀。[`readColdSessionLog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/cold-read.ts#L34-L59) 先读、关句柄，再把中断结尾拼到返回数组。[`ToolCallRecovery`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L105-L130) 按调用标识维护未决项。看 [`openTurnClosers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53-L96) 的最后几行，时间沿用最后一条有效记录，先关步骤再关回合。因此连续查询两次不会凭空制造两个不同的发生时刻。

[Go 的 Recover](../go/internal/sessionquery/recover.go)和 [TS 的 recover](../ts/query-recover.ts)只构造返回值。回到[第 37 章](37-outcome.md)比较真正接管写锁的恢复者。这里的读者既不写修复行，也不发起模型请求。课程校验了这里用到的回合、步骤和调用关系，第三方事件的整套格式校验仍交给对应宿主。

## 进阶实作　恢复连续前缀和只读结尾

```sh
go run ./cmd/learn -deep 121
go test -overlay=./_deep121/overlay.json -v ./internal/sessionquery -run '^TestDeep121'
```

在 `_deep121/read.go` 重建 [`parseLog`](../go/internal/sessionquery/read.go)，用[进阶测试](../go/internal/sessionquery/deep121_test.go)检查。

把连续事件 0、1 后面接上序号 9。缺口后没有回合提交，查询可交付前缀及中断结尾。如果后面又出现完整的 `turn/end`，主动报坏档，不能把已经声称完成的回合悄悄裁掉。用 `bytes.Equal` 检查输入缓冲区前后相同。

[120 在线状态和磁盘记录算几份会话](120-twosources.md) ← [全书目录](README.md) → [122 沿父指针找到会话的来处](122-familytrace.md)
