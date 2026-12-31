# 25 只停下 price，为什么 stock 还要继续

同时请两位同事帮忙。`price` 在等一个很慢的报价接口，`stock` 正在查库存。你发现查价条件写错了，决定只停掉这次查价。过一会儿还要补一句“按新条件再查”。

把下面三个时刻标在草稿上。一是发出了停止请求，二是报价接口真的断开，三是父级读到了结束原因。这三个时刻能合写成一句 `delete(children, "price")` 吗？

## 1　先让两条请求能分别停止

在 `go` 目录运行，打开 [Test25OneChild](../go/learn/25_interrupt_test.go)。

```sh
go run ./cmd/learn 25
go test -v ./_work -run '^Test25OneChild$'
go test -v ./_work -run '^Test25([^0-9]|$)'
```

测试在一个父 `context` 下分别调用两次 `context.WithCancelCause`。每次得到一个可传给下游的 `Context` 和一个掌握在工作调度方手里的停止函数。请求通过 `ctx.Done()` 感知停止，观察者还可以通过 `context.Cause(ctx)` 知道谁要求停。

```text
parent
  ├── price 的本次请求    cancelPrice(ErrParentStop)
  └── stock 的本次请求    仍在工作
```

起点直接传 `context.Canceled`，第一个断言先丢了“由父级要求中断”的信息。在 `_work/25_interrupt.go` 中先把参数换成 `ErrParentStop`，再跑两个测试。第一个会通过，第二个仍然失败。库存助手居然也能让查价助手停下来。

**分清两种权限。** [上章](24-followup.md)允许同树成员互发消息。原版 DSH 的 [`interrupt_agent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/index.ts#L118-L140) 还能单独关掉中断工具。即使打开了它，模型只填目标，谁在提出请求由运行器判断。把 `caller` 放进模型可以填写的 JSON，就等于允许一个孩子自称根。

## 2　先检查谁来喊停，再看哪一轮还活着

按表里的顺序修改 `Interrupt`。练习已经把名字解析成了 ID，并且只处理一层本地任务。

| 调用者 | 目标 | 预期 | 为什么 |
| --- | --- | --- | --- |
| price | price | `UNAUTHORIZED` | 不给自己的工具调用制造自我中断 |
| lead | 已清理的 p1 | 正常返回 | 重复请求不应恢复旧会话 |
| stock | 活着的 p1 | `UNAUTHORIZED` | 同级任务没有管理对方的权限 |
| lead | 活着的 p1 | 调用一次 p1 的停止函数 | 目标对应自己的一个后代 |

原版 [`authority.agent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L216-L234) 首先检查请求者是否仍是那个运行实例，再拒绝自停。已经没有活跃执行者时，它直接返回。找到了活跃执行者，[`activation.ancestors`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L235-L245) 还会核对树根及祖先链。[第 118 章](118-stopbranch.md)再扩展到多层。当前练习只有 `desk` 能成为祖先，因此判断可以缩短为以下几行。

```go
if caller == target { return ErrNoAuthority }
stop := t.Cancel[target]
if stop == nil { return nil }
if caller != t.Root { return ErrNoAuthority }
stop(ErrParentStop)
return nil
```

```sh
go test -race -count=10 ./_work -run '^Test25([^0-9]|$)'
```

对照[参考代码](../go/learn/25_interrupt.go)。测试在 `Interrupt` 返回后立刻检查两个回合都还登记着。试着在 `stop` 后面插入 `delete(t.Cancel, target)`。会看到“发出中断请求，不能替工作者提前结算”。如果你抢先归还名额，下一次追问可能和旧的写入者争同一份文件。

## 3　保留以后追问的能力

原版 [`keepInbox`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L244-L255) 对本地任务取消当前回合，留下已经收下的输入。切开“回合”和“会话”后，就能解释为什么测试会删除旧的停止函数，再为 `p1` 建立一个全新的 context。已经关闭的 `Done` 通道不会自动复原。复用上一次的 context，新一轮在第一次 I/O 之前就会失败。

从 [Go 的 run 路径](../go/cmd/dsh/sdk_session.go) 搜索 `turnCancel`，按登记、撤下、记录结束原因找到对应位置。实际服务用每轮的 `CancelFunc` 和会话来源推导原因，基础练习用 `CancelCauseFunc` 单独示范原因的传播。再到 [TS 的 interruptAgent](../ts/sdk.ts) 查 `turnCancellation`，对比 `AbortController` 的生存期。

原版服务端发出 [`subagent.finished`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L262-L277) 才有任务的结束结果。拿到工具回执时，不能假设网络已经断开。下面的三方实验把三份证据分开检查。

```text
工具结果              interrupt requested for agent price
子会话 turn/end       {"kind":"aborted","reason":{"kind":"parent"}}
SDK subagent.finished status=error   stopReason=aborted
```

继续追问沿用同一 ID，下一次结束原因可以是 `completed`。课程验证本地一层的中断和后续追问，原版还有外部执行和更深的后代。对已提交却在停机时未交付的消息，仍要单独做崩溃恢复实验。

## 进阶实作　证明取消到达 HTTP 服务

```sh
go run ./cmd/learn -deep 25
go test -overlay=./_deep25/overlay.json -v ./cmd/dsh -run '^TestDeep25([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep25_test.go)的起点只回复成功。打开 `_deep25/sdk_control.go` 的 `interruptAgent`。

1. 检查只有一个字符串参数 `agent`。从 `s.lead()` 找到根，在根锁内确认上下文、解析 `lead` 或本树成员。未解析的多段路径应得到 `AGENT_NAME_NOT_FOUND`，单个 ID 没有活跃实例可以空操作。不要调用 `reopenChildLocked`。
2. 拒绝自己和对活跃兄弟的越权。只有持有目标子锁时才能读取本轮的 `turnCancel`。调用后就释放锁，不要在这里等 HTTP 请求退出。若工作者需要同一把锁才能写 `turn/end`，持锁等待就会把双方困住。
3. 先跑进阶测试，再和 [interruptAgent](../go/cmd/dsh/sdk_control.go) 对照。下一条命令仍然使用你的替换文件，启动一份真正的 Go SDK 子进程和一个只监听本机的模拟模型。

```sh
go test -count=1 -overlay=./_deep25/overlay.json -v ./cmd/dsh -run '^TestControlFlow$'
```

也可以不生成任何练习，直接运行四章的连贯实验。无需模型密钥和 Node。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestControlFlow$'
```

[实验脚本](../go/cmd/dsh/sdk_control_flow_test.go)里有两个通道。先预测删掉它们会影响哪条断言。

- `started` 在第一次查价请求进入 HTTP 服务后才关闭。脚本等它关闭才查名单并请求中断。慢接口只在自己的 `ctx.Done()` 到来时退出。
- `waiting` 在父级发出 `wait_agent` 后关闭。第二次查价等到这里才返回，保证等待和交付有因果关系。父模型的下一次请求必须同时含 `timedOut=false` 和新价格。

预期看到“第一次等待结束 [start inspect stop] [aborted]”和“同一子 ID，父级实际收到 [aborted completed]”。两次等待把同一个孩子的两次启动隔开。最后的列表来自父级的 `user/message`，同时还要对上两条 SDK 结束通知。

**再做一次反向排查。** [三方契约](../tests/contract.mjs)中 `cancels one HTTP request` 多放了一条库存请求。它要求报价连接结束时库存连接仍然开着，放行后库存可以正常完成。第一次查价没有留下助手回答，第二次请求可能把旧的 `hold-price` 和新的 `recheck-price` 放进同一个用户块序列。若模拟服务先认旧词，就会再次扣住本该放行的请求。观察块的组成，再判断该由哪条输入驱动下一步，比延长超时更有效。

[24 继续旧对话](24-followup.md) ← [全书目录](README.md) → [26 读取真实文件](26-page.md) · [还有哪些原版能力待验证](../docs/go-gaps.md)
