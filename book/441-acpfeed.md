# 441 编辑器为什么先收到一次用量更新

给编辑器接上正式的 ACP 客户端，允许写一次收据。原本预想第一张卡片是 `tool_call`。真正收到的第一条通知却是 `usage_update`。这一步用原版、Go 和 TS 同一个实验解释为什么。

一个回合里可能调用模型两次。第一条助手消息只要求调用工具，也消耗上下文。第二条助手消息才给人读。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 441
go test -v ./_work -run '^Test441'
```

打开 `_work/441_acpfeed.go`，补全 `DeskUpdates`。先读[测试输入和预期](../go/learn/441_acpfeed_test.go)，再核对[参考实现](../go/learn/441_acpfeed.go)。

## 第九步　把持久记录投影成界面动作

先只看一种事件来源。输入是 Agent 已提交的事件，输出是客户端需要的通知。界面可以根据它们更新文字、工具卡片或上下文用量。

| 输入 | 编辑器收到 | 原因 |
| --- | --- | --- |
| 助手只发工具请求，有用量 | usage_update | 这条消息没有可显示正文 |
| tool/call | tool_call | 卡片状态进入 in_progress |
| tool/result | tool_call_update | 用相同调用编号完成卡片 |
| 助手发文字，有用量 | agent_message_chunk，随后 usage_update | 先显示内容再更新用量 |

在 Go 中先按会话过滤，再按类型投影。助手内容是一个数组，每个可见块都可能独立发通知。用量跟在**这条消息**后面追加一次。在最后一行放两个文字块，预测总共会收到多少条通知。

## 用反例检查实现

把用量逻辑挪进块循环。第一行没有文字，可见用量就会丢失，最后一行若有多个块还会重复计数。把它挪回循环之后。再把工具改成被拒绝，卡片应该显示失败，模型仍可以解释原因并给出正常的最终回复。

这里还出现过一次真实的移植错误。Go 复用用户输入块解码，只有 text 类型会填 Text，reasoning 的同名字段落到了 Extra。模型流里明明有标记，界面却少了思考通知。现在输出用单独的 `acpOutputBlock` 提取允许展示的文字与附件。运行 `node --test --test-name-pattern="^DSH acp .*retains typed" tests/contract.mjs`，确认模拟标记保留下来、空块不占位、签名字段没有传到界面。

## 原版 DSH 怎样处理这一步

- [`onSessionEvent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/session.ts#L324-L350)　先看事件从哪个会话进入，再看如何保护通知的输出顺序。复核事件和编辑器通知并非一一对应。
- [`assistantUpdates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/updates.ts#L16-L48)　思考和文本如何生成不同的块？即使模型本步只请求工具，也可能有独立的用量通知。
- [`toolCallUpdate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/updates.ts#L52-L87)　沿 toolCallId 追踪标题、原始入参和最终状态。工具结果中的错误位决定卡片状态。

原版通过队列保持异步输出顺序。Go 的 `acpAgent.observe` 在处理已提交事件时更新用量投影并依次发送，TS 的 `observe` 顺序等待每次通知写入。基础题把用量压成布尔值。运行时还要有可用的窗口大小，才知道界面里应该显示的分母。

## 进阶实作　编辑器为什么先收到一次用量更新

```sh
go run ./cmd/learn -deep 441
go test -overlay=./_deep441/overlay.json -v ./cmd/dsh -run '^TestDeep441'
```

编辑 `_deep441/sdk_acp.go` 中的 `observe`。检查[进阶断言](../go/cmd/dsh/deep441_test.go)，再对照 [Go 运行时](../go/cmd/dsh/sdk_acp.go)和 [TypeScript 的 `observe`](../ts/acp-updates.ts)。

进阶题故意不提供用量，专门核对工具参数还原、编号和两种消息块。再运行上一章的官方客户端实验，实测带用量时的五条通知。注意客户端还发出过反向审批回复，它属于请求响应通道，不能塞进这五条 `session/update` 的计数里。

[440 等待写入审批时谁来读下一行](440-acpreply.md) ← [全书目录](README.md) → [442 点了取消以后何时可以交出会话](442-acpdrain.md)
