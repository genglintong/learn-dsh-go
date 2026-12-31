# 44 同一个孩子重新打开，旧回调还能送达吗

把前面的写草稿任务委派给 `price`。启动时有个很慢的检查动作。它返回之前，孩子可能已经交付、关闭，随后又因为父级的一条追问从同一份档案恢复。两次的会话 ID 一样。旧检查给出的建议应该发给谁？

如果只拿 ID 去查当前在线表，你很可能把上一轮的检查结果送给新开的孩子。我们要同时记住长期身份和这一次活跃对象的寿命。

## 1　观察一个迟到的函数返回值

在 `go` 目录运行，先读 [Test44](../go/learn/44_residency_test.go)，再打开 `_work/44_residency.go`。

```sh
go run ./cmd/learn 44
go test -v ./_work -run '^Test44([^0-9]|$)'
```

先读 `Test44NoLateInjection`，跟着这段代码标出两个不同的指针。这里的 `WorkerVisit` 只模拟一次打开到关闭。

```go
old := &WorkerVisit{Session: "price"}
deliver := old.OnLifecycle("SubagentStart")
old.End()
fresh := &WorkerVisit{Session: "price"}
accepted := deliver([]string{"late"})
```

期望 `accepted` 为假，`old.Claim()` 和 `fresh.Claim()` 都为空。闭包 `deliver` 保存了旧对象的指针。新建一个同名对象并不能改变它。接下来要处理旧对象已关闭、以及关闭与回调同时执行这两件事。

1. 在返回的闭包里先检查触发点和文本数量。`SubagentStop` 可以观察，不能让已结束的任务再开一步。
2. 让 `End`、`Claim` 和回调共用同一把互斥锁。读取 `closed` 和追加切片必须在一次加锁里完成。若读完先解锁，`End` 就可能插进两者之间。
3. 在锁里拒绝已经关闭的对象。新提示用 `slices.Clone` 留一份，调用者之后改自己手里的切片不应改写消息。
4. 用竞态检测重复测试。不要把「刚好没撞上」当作证明。测试允许两种合法顺序，关闭之后的调用一定要被拒绝。

```sh
go test -race -count=20 ./_work -run '^Test44([^0-9]|$)'
```

对照[Go 参考实现](../go/learn/44_residency.go)。这段练习故意不让回调做外部 IO。真实的命令也在锁外运行，写观察记录时才进入会话自己的临界区。

## 2　原版 DSH 在哪一次激活上注册检查

从 [`runInfo`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1117-L1141) 找到这次激活的 `runId` 和长期 `childId`。冷启动后，仍然是同一份子档案，启动与结束这一对事件却属于新的一次运行。

打开 [`SubagentStart`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L293-L305)。原版先取得这次的孩子，异步命令返回时向该对象 [`inject`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L180-L187)。如果第一步的模型请求已经发出，这条提示不能改写那次请求。它可以等下一步使用。[`SubagentStop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L306-L313) 用这次运行关联的孩子取得最终目录，输出不会用作新的输入。

[`subagentPayload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L356-L369) 中 `agent_id` 代表孩子，通用匹配对象是 `general-purpose`。结束时多出 `stop_hook_active: false`。别把模型可见的昵称 `price` 当作这个 ID，也不要把上一章的 `Stop` 规则用到 `SubagentStop`。

Go 用 [childHook 与 acceptChildContext](../go/cmd/dsh/sdk_turn_hooks.go) 持有这次的 `*sdkSession`，并检查该对象还有没有正在运行的工作。[TS](../ts/sdk.ts) 持有这次的 `Session`，将写入与工作目录操作串行化。原版用激活 ID 维护开始和结束的对应关系。三者的内部数据结构不同。

## 3　把回调准确放在一次 HTTP 请求中间

仓库根目录运行。这个实验只操作临时工作区，父子都用回环模型。

```sh
npm run build
node --test --test-name-pattern='chapter 10 SDK lifecycle .*directs' tests/contract.mjs
```

读 [familyHookPatch](../tests/contract.mjs)。子任务的第一次模型请求停在回环服务里。确认已经进入后才创建 `model-entered`，允许启动处理器返回。看见子档案的 `next-step` 确实收到新提示，才放行 HTTP 响应。最后检查子任务收到了启动上下文和延迟提示，父级两条都没收到，结束处理器只留下一个完成标记。

这个过程在原版、Go 和 TS 上分别跑过。把回调故意拖到旧对象已经关闭之后，是本章 Go 练习单独覆盖的边界。还没有由这组实验证明任意插件与远端子任务的时序相同。

## 进阶实作　拦下不再属于当前孩子的提示

```sh
go run ./cmd/learn -deep 44
go test -overlay=./_deep44/overlay.json -v ./cmd/dsh -run '^TestDeep44([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep44_test.go)在真实 [acceptChildContext](../go/cmd/dsh/sdk_turn_hooks.go) 中先准备消息，再持锁核对存活状态与取消状态。唯一一次允许的追加要经由 `queueStepInputLocked` 落盘。回到[第 33 章](33-relay.md)，解释为什么直接向 `notices` 做一次 `append` 无法通过验收。

[43 模型已经回答，为什么还要再走一步](43-stopping.md) ← [全书目录](README.md) → [45 走进子目录，应该读哪几份项目说明](45-roots.md)
