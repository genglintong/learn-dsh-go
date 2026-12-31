# 42 输入检查还没结束，目录已经变了

用户在项目根目录提交问题。一个检查命令要花几秒才能返回。这几秒里，宿主把工作目录切到 `pkg`。模型第一次发出的请求会包含新目录吗？它也会同时收到「刚刚切了目录」那条通知吗？

先写下两个预测。用两个变量分别跟踪**当前目录**和**已经取走的一批输入**，才容易解释真实结果。

## 1　让检查函数主动制造一次并发变更

在 `go` 目录运行，先读 [Test42](../go/learn/42_propose_test.go)，再打开 `_work/42_propose.go`。

```sh
go run ./cmd/learn 42
go test -v ./_work -run '^Test42([^0-9]|$)'
```

测试把一次并发交错缩成一个同步回调。起点的队列有 `init`，用户刚提交 `ready`。`check` 会在返回前把目录改成 `pkg`，并把 `moved` 添加到同一个收件箱。这样每次都能撞上同一个时点，无需休眠。

| 时间 | 这一批归谁处理 | 共享队列 | 目录 |
| --- | --- | --- | --- |
| 取之前 | 未取 | init | root |
| 取完，加上问题 | init、ready | 空 | root |
| 执行检查 | 仍是 init、ready | moved | pkg |
| 进入第一步 | init、ready、pkg、test | moved | pkg |
| 提出第二步 | moved | 空 | pkg |

在 `ProposeInput` 里先保存 `*queue`，马上将共享位置置为 `nil`。这样检查函数追加 `moved` 时，消息进的是下一批。若改成检查结束后再清空，刚到的通知就丢了。真实并发还需要互斥，Go 在 [takeHookBatchLocked](../go/cmd/dsh/sdk_turn_hooks.go) 中持锁移动前缀，运行命令前释放锁。

接着把用户文本放在这批通知之后。调用 `check` 时按块连接成 `initready`，中间没有自动添加的换行。检查通过才读取目录快照、追加本次返回的 `test`。**检查输入**是一个字符串，**模型输入**仍然是多条消息。

拒绝分支直接返回，不调用 `snapshot`。如果上一轮只有工具结果，收件箱为空，就跳过输入检查，仍然允许把工具结果交给模型。对照[Go 参考实现](../go/learn/42_propose.go)逐一勾掉三条断言。

## 2　原版 DSH 的三个入口

1. [`SessionStart`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L212-L224) 调用 `inject`。新建时的匹配对象是 `startup`，恢复时是 `resume`。启动提示可以等第一条用户问题一起进入，打开日志本身不会消耗一次模型调用。
2. [`claim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L197-L207) 先取下一步通知。若本次还要打开回合，再取一条下一回合的输入。[`preStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L285-L311) 把已取走的集合传给检查程序。新的通知只能留给下一次认领。
3. [`promptPayload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L341-L347) 只提取文本块。[`UserPromptSubmit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L226-L244) 在没有新消息时直接交给下一个处理器。拒绝时返回 `reject`。允许时把附加上下文放在下游已经准备好的消息之后。

对照 [Go 的 proposeStep](../go/cmd/dsh/sdk_turn_hooks.go)、[开步与快照](../go/cmd/dsh/sdk_directory.go) 和 [TS 的 proposeStep 与 startStep](../ts/sdk.ts)。初次被拒绝时，回合的 `turn/start` 和 `turn/end` 仍然存在，结束原因是 `blocked`。这一批没有 `step/start`、`user/message` 或模型请求。**收件箱事件可能已有输入**，这项检查不能承担删除日志的责任。

## 3　让一个真实进程在检查中途切目录

从仓库根目录运行。

```sh
npm run build
node --test --test-name-pattern='SDK turn hooks .*reserve|SDK turn hooks .*discard|SDK turn hooks .*empty claim' tests/contract.mjs
```

打开 [movingHookProject](../tests/contract.mjs)。等检查命令创建 `checking`，宿主向 SDK 发 `session/working-directory/set`，收到回执后写 `release`。两份标记只属于临时目录。此刻才允许第一次检查结束，期间模型请求数必须为零。

固定版本原版、Go 与 TS 的实测都只有一份目录快照，内容为 `pkg`。`working-directory` 通知出现在第一次 `step/end` 后。第一步能知道自己在哪，第二步才收到移动通知。这是当前调用链的观测值。只读 `claim` 可以推断通知归属，无法单凭它确定快照的取值。

## 进阶实作　构造检查器真正拿到的输入

```sh
go run ./cmd/learn -deep 42
go test -overlay=./_deep42/overlay.json -v ./cmd/dsh -run '^TestDeep42([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep42_test.go)打开 `sdkStepProposal.text`。本批两条通知的文本块分别是 `[A,B]`、`[尾]`，问题带 `now`、`!` 和一块图片。期望 `AB尾now!`。没有独立问题时结果是 `AB尾`。当前检查将来才生成的 `hint` 不能回到检查输入。

[41 哪一条提示能进入下一次请求](41-hints.md) ← [全书目录](README.md) → [43 模型已经回答，为什么还要再走一步](43-stopping.md)
