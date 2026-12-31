# 37 文件已经改过，工具结果却没有留下

`price` 要把报价写进 `proof-of-total.txt`。它看到初稿已经出现在项目目录里。审阅者又把内容改成确认后的金额。偏偏子进程没能留下成功结果。

下一轮模型先翻历史。它只看到自己提过一次 `write`，没有对应的 `tool_result`。如果运行时重新执行上次写入，审阅者的改动可能消失。如果补一个“写入成功”，又在没有证据时编造了结论。怎样既补全消息又保护文件？

## 1　把工具的一生拆成三个事件

先打开原版 DSH 的 [`ToolCallRecovery`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L101-L129)。它关心本步骤里哪些工具请求还欠一份回答。随着 [`observe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L116-L147) 读到的事件变多，记录也在变化。

| 到了哪里 | 可以确定什么 | 恢复时怎样做 |
| --- | --- | --- |
| `assistant/message` 内有 `tool_use` | 模型提出了这项操作 | 若无后续记录，补 `TOOL_NOT_STARTED` |
| `tool/call` | 持久日志里有开始序号 | 若无结果，补 `TOOL_OUTCOME_UNKNOWN`，关联开始序号 |
| `tool/result` | 已有一份回答，可能成功也可能报错 | 不再补 |

“没有开始记录”描述的是可读日志。外部世界可能比日志先前进，尤其是追加仍在缓冲区时。不能只靠这张表决定一次有副作用的调用可以自动重做。

## 2　用 Go 填上模型历史里的空位

在 `go` 目录运行，先读 [Test37](../go/learn/37_outcome_test.go)，再打开 `_work/37_outcome.go`。

```sh
go run ./cmd/learn 37
go test -v ./_work -run '^Test37([^0-9]|$)'
```

同时收到 `save`、`finished`、`notify` 三个请求。第一个在序号 18 有 `tool/call`。第二个有开始和结果。第三个只有模型请求。先把纸上的预期结果写成两行。

```text
save     TOOL_OUTCOME_UNKNOWN   来源 18
notify   TOOL_NOT_STARTED       无来源
```

实现 `CloseCalls` 时沿原切片遍历。跳过已结项。没有开始记录的，保持来源序号为零。开始过的，保留那个正数。测试故意检查原输入仍然没有被改成 `Settled=true`。算出了修复计划与修复已经写入是两件事。复跑后对照[Go 参考实现](../go/learn/37_outcome.go)。

原版 [`results`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L157-L182) 沿未结项的次序逐个造结果。在 [`TOOL_OUTCOME_UNKNOWN`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L178-L196) 附近看 `sourceEventSeqs` 什么时候存在。模型要用原始 `toolCallId` 把问答对上，SDK 消费者还要用事件序号回查开始位置。

## 3　验证文件没有被偷偷写第二次

回仓库根目录运行下面两条命令。实验只使用测试进程的临时项目。

```sh
npm run build
node --test --test-name-pattern='SDK recovery .* checks disk' tests/contract.mjs
```

打开 [cutFileEffect](../tests/contract.mjs)。这次要跟踪两份相互独立的状态。

1. 让子任务实际写出一份初稿。测试模型收到工具结果后停住，测试程序结束这份 SDK 进程。
2. 在临时 V4 里只保留到 `tool/call`，相当于记录了开始但没留下结果。在项目文件上模拟人工复核，写入 `reviewed amount 21`。
3. 让接手者打开父会话并等待。模型请求数应保持不变。随后才通过新消息唤醒 `price`。
4. 模型在历史中必须看到原调用 ID 和未知结果。脚本模型下一步明确请求 `read`。SDK 事件一共只有原来的 `write` 和后来的 `read`。检查读到的确认金额，再从磁盘独立读一次。
5. 换一份前缀，只留模型建议，移走初稿模拟文件从未写入。此时模型得到未开始提示，显式读文件返回 `FS_NOT_FOUND`，没有多出文件。

这是两次受控的故障重建。运行时负责修复消息和避免自动执行。**主动读回文件是脚本模型的决策**。若换成真实模型，还要观察它收到失败结果后究竟选了什么。

## 进阶实作　补结果时不再调用工具

```sh
go run ./cmd/learn -deep 37
go test -overlay=./_deep37/overlay.json -v ./cmd/dsh -run '^TestDeep37([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep37_test.go)只给日志和待结算清单，连实际工具实现都没传入。先沿 [Go writeToolResult](../go/cmd/dsh/sdk_tools.go) 找到设置 `settled` 的地方，确保追加失败时不能宣称已交付。再把同一份结果放进要交给模型的历史。重复调用修复函数时，第二次应得到空列表。

读 [TS 的 interruptedTool](../ts/sdk-tools.ts) 和 [Projection.repair](../ts/sdk-recover.ts)。核对事件次序，先补工具结果，再补 `step/end`，最后是 `turn/end`。工具结果晚于回合结束会破坏原来的问答位置。

还有一个假设没验证。假如另一份 SDK 也同时读到了相同的残缺前缀，谁来阻止两个进程各补一次？

[36 同一份代码，子任务能借用父任务的读取记录吗](36-worker.md) ← [全书目录](README.md) → [38 谁有权接手一个还没写完的会话](38-lease.md)
