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

## 4　三张写入申请，第二张还在等你点头

这次保留实际落盘的日志，不剪前缀。脚本模型一次提出三条 `write`。你只批准第一笔，第二次审批弹出后，强制结束测试进程。接手时把模型从 Pro 切到 Flash。先猜一下，第二笔是“未开始”还是“结果未知”？

在仓库根目录，沿用上一节构建的二进制运行下面的实验。

```sh
node --test --test-name-pattern='SDK interrupted writes ' tests/contract.mjs
```

打开[审批中断实验](../tests/sdk-interrupted-writes.mjs)，依次找 `approval`、`observedV4`、`restart`、`replay`。默认 Go 和 TS 各当一次写者、各当一次接手者，共四对。按[原版工具检查的配置](../docs/sources.md#工具目录更新与调用时点)设好三个变量后共九对。只在临时目录运行。若测试提示写入没有经过审批，先验证原版 Hook 包能被导入，缺失依赖时应停下检查。

| 模型提议 | 强停前的磁盘证据 | 恢复写什么 | 文件结果 |
| --- | --- | --- | --- |
| `saved` | 有调用，有成功结果 | 沿用原结果 | 只有第一份报价，文件身份和两种时间戳都没变 |
| `waiting` | 有调用，仍在审批，没有结果 | `TOOL_OUTCOME_UNKNOWN`，关联调用开始序号 | 未生成第二份 |
| `later` | 只有提议 | `TOOL_NOT_STARTED`，没有对应的开始序号 | 未生成第三份 |

**为什么第二笔没有执行写文件，还要报未知？** 顺着原版 [`startCall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L154-L164) 读。先执行 `settlement.start`，才进入 `pipeline.prepare`。审批在后一步。恢复程序只能看日志，不能拿测试者额外知道的“没有点批准”当依据。Go 版在 [writeToolStart](../go/cmd/dsh/sdk_tools.go) 记序号，[repair](../go/cmd/dsh/sdk_recover.go) 补全结果。对照 [TS 的恢复投影](../ts/sdk-recover.ts)找相同的两条分支。

这里有两个容易测错的地方。

1. 宿主在管道里看到了审批请求，JSONL 文件可能还没写到对应行。实验等到磁盘里出现第二个 `tool/call` 的完整行再杀进程。若仅等审批弹出，原版有时只留下第一笔。固定多睡几毫秒也不能证明先后关系。
2. 新宿主先 `session/resume` 再退出，此时请求总数还是 1，日志已新增一次 `model/selection`。第二次重开后才主动请求 `read`。在原版 [`modelSelectionProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L73-L90)和 [Go 的 currentSelection](../go/cmd/dsh/sdk_request_header.go) 找 `pending` 与上次用过的模型。匹配的新请求头才消费选择。最后三次回环请求依次为 Pro、Flash、Flash，第二次能看见按原顺序排列的一成功、两失败。这里验证路由和重放，不评价模型回答的质量。

## 进阶实作　补结果时不再调用工具

```sh
go run ./cmd/learn -deep 37
go test -overlay=./_deep37/overlay.json -v ./cmd/dsh -run '^TestDeep37([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep37_test.go)只给日志和待结算清单，连实际工具实现都没传入。先沿 [Go writeToolResult](../go/cmd/dsh/sdk_tools.go) 找到设置 `settled` 的地方，确保追加失败时不能宣称已交付。再把同一份结果放进要交给模型的历史。重复调用修复函数时，第二次应得到空列表。

读 [TS 的 interruptedTool](../ts/sdk-tools.ts) 和 [Projection.repair](../ts/sdk-recover.ts)。核对事件次序，先补工具结果，再补 `step/end`，最后是 `turn/end`。工具结果晚于回合结束会破坏原来的问答位置。

还有一个假设没验证。假如另一份 SDK 也同时读到了相同的残缺前缀，谁来阻止两个进程各补一次？

[36 同一份代码，子任务能借用父任务的读取记录吗](36-worker.md) ← [全书目录](README.md) → [38 谁有权接手一个还没写完的会话](38-lease.md)
