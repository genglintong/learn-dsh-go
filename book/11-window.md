# 11 上下文放不下时，保留哪几条消息

上一章留下很多可靠的回合。现在给模型的输入设一个很小的预算，最多六条消息。最近三次对话分别产生了 2、5、2 条。直接截取最后六条，算术上没超标，为什么下一次请求仍可能被拒绝？

## 1　先用纸剪一次

```sh
go run ./cmd/learn 11
go test -v ./_work -run '^Test11([^0-9]|$)'
```

`11_window_test.go` 真正跑了三次 `App.Run`，再从 `Replay` 拿到记录。用 `U` 表示用户，`A` 表示助手。把九条写在一行。

```text
位置      0   1     2      3      4      5      6     7   8
角色      U   A  |  U      A     tool   tool    A  |  U   A
内容     hello      report 3   结果1  结果2  答案    bye
                           ↑
                    直接取最后 6 条从这里开始
```

第一个留下的角色变成了助手，用户提出的 `report 3` 被裁掉。再把预算缩成 5，从位置 4 开始时，连要求执行工具的助手消息也没了，只剩两条无从解释的结果。**窗口边界同时也是协议边界。**

`_work/11_window.go` 的起点把回合摊平再切片。这个操作丢掉了你最需要的信息，哪些消息应该一起进出。先不要摊平。

## 2　把窗口从右往左推

本章选择一条保守规则，保留最新若干个**连续、完整**的回合。如果最新回合本身放不下，明确返回错误。试着在每次循环后写出 `start` 和 `budget`。

| 初始预算 | 第一步拿走 bye 两条 | 第二步面对 report 五条 | 最终保留 |
| --- | --- | --- | --- |
| 1 | 放不下 | 不进入 | 报错 |
| 2 | 余 0 | 停 | 2 |
| 6 | 余 4 | 停，不能跳过中间去拿 hello | 2 |
| 7 | 余 5 | 正好取完 | 7 |
| 9 | 余 7 | 取完还剩 2，可以拿 hello | 9 |

在 import 中加回 `"errors"`。`start` 表示已经纳入的第一条回合记录，初值在末尾后一位。`start > 0` 后再访问 `start-1`，这样空历史也能处理。

```go
start := len(history)
for start > 0 {
    cost := len(history[start-1].Messages)
    if cost > budget {
        break
    }
    budget -= cost
    start--
}
if len(history) > 0 && start == len(history) {
    return nil, errors.New("latest turn does not fit")
}
```

现在才从 `history[start:]` 正向遍历，用 `append(messages, record.Messages...)` 建一份新的输出。向后挑选、向前排列，避免把每轮因果关系反过来。不要从原日志删除任何条目。

## 3　自己写一个能抓住错误的断言

重跑 `go test -v ./_work -run '^Test11([^0-9]|$)'`，再把表里的 `{6, 2}` 旁边加一组 `{5, 2}`。在预算为 7 的用例中，取 `view[1].ToolCalls[0].ID` 和 `view[2].ToolCallID` 做相等检查，先确认切片长度再下标访问。重新读取 `all[1].Messages` 应仍有五条。

为什么不把总长度超限的那一轮也“塞一点进来”？因为单独多留一个结果可能比少留几条更糟。生产系统还有另一种办法，摘要替换。此时要能回答摘要覆盖了哪些旧消息，以及摘要生成时会话有没有变化。

## 4　原版 DSH 能在哪里剪

- **计价单位。** [`selectCompactableRange`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L118-L140) 核对可见节点与测量结果，再从尾部累计 token。这里用消息条数演算，长文与一个字花费相同，不能据此估算实际模型费用或容量。
- **切口。** [`toolPairingBalancedBefore`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L141-L153) 会把切口向前移动到配对平衡的位置。对照 [`toolPairingBalancedAfter`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction/src/tool-pairing.ts#L105-L125)，思考在某节点前切与后切相差了哪条事件。原版的保留目标和本章的硬上限语义不同。
- **稳定性。** [`assertSelectedSpanStable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L437-L466) 检查选定区间。第 8 章看到的请求消息可以变化，不能把耗时摘要无条件套到另一个版本。

沿项目的 [Go `buildSDKSurface`](../go/cmd/dsh/sdk_compact.go) 与 [TS 压缩实现](../ts/sdk-compact.ts) 读投影，沿 [Go 压力测量](../go/cmd/dsh/sdk_context_pressure.go) 与 [TS `ContextPressureProjection`](../ts/sdk-context-pressure.ts) 读计价。要缩短一条工具结果，再看 [Go `verifyToolPrune`](../go/cmd/dsh/sdk_prune.go) 和 [TS 同名校验](../ts/sdk-prune.ts)。这些是扩展阅读，练习中的 `Window` 没有调用摘要模型。

## 迁移题

现在让预算按每条消息的 UTF-8 字节数计算。先写一条中文和一条英文，把“成本函数”作为参数传入，保持切口逻辑不变。你会发现 `len(text)` 与字符数不同，二者又都不等于模型 token 数。先能替换计价策略，再讨论接入真实测量。

下一章把注意力转向五条消息正中间。两次工具调用如果都只读，能不能同时做，仍让第二次模型请求保持原来的顺序？

[失败用例](../go/learn/11_window_test.go) · [Go 参考实现](../go/learn/11_window.go)

---

[10 模型已经答完，提交却失败了](10-audit.md) ← [全书目录](README.md) → [12 三次查询，两个槽位，按什么顺序交卷](12-batch.md)
