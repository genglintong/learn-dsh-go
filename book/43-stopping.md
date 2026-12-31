# 43 模型已经回答，为什么还要再走一步

再跑一次第 40 章的程序。第一步模型要求写文件，第二步已经给出 `ready`。为什么终端要等第三次 HTTP 请求结束，才收到这一回合的最终答复？

```sh
go test -v -count=1 ./cmd/dsh -run '^TestReviewBoundary$'
```

[固定检查命令](../go/cmd/dsh/sdk_review_flow_test.go)第一次看到停止请求时写下 `.checked`，并返回 `block`，理由是 `verify one last time`。第二次见到标记就放行。工具已经执行完，新的工作来自停止检查。

## 1　数步骤，不要数回合

| 事件顺序 | 模型这次看到的新增内容 | 接下来谁做决定 |
| --- | --- | --- |
| 回合 1，步骤 1 | 启动说明、用户问题、提交提示 | 模型提出一次写入，工具被执行，后置结果被拦下 |
| 回合 1，步骤 2 | 纠正结果、检查提示、新的提交提示 | 模型回答 ready，停止处理器要求再检查一次 |
| 回合 1，步骤 3 | 停止理由和输入检查提示 | 模型回答 verified，停止处理器通过 |
| 回合 1 结束 | 没有下一步 | 宿主收到空闲通知 |

这条记录里有七次回合内检查。第一步的输入、工具前和工具后各一次，第二步和第三步各做一次输入和一次停止检查。启动处理器在回合之前执行，不能拿它凑第八对回合内事件。

## 2　亲手写两次队列检查

在 `go` 目录运行，先读 [Test43](../go/learn/43_stopping_test.go)，再打开 `_work/43_stopping.go`。

```sh
go run ./cmd/learn 43
go test -v ./_work -run '^Test43([^0-9]|$)'
```

`ContinueAfterStop` 的调用者已经结束本步。函数只负责决定当前回合是否继续。

1. 先问 `pending()`。已经有人发来消息，就直接继续。如果这时又调用停止处理器，可能平白多提交一条重复请求。
2. 运行 `stop()`。拒绝意味着对当前答案仍不满意。把理由变成一条新输入。理由为空时使用默认提示。
3. 入队失败要返回错误，不能报告「已继续」。达到本地预算时直接返回 `round_limit`，不要给未来的用户留下孤立通知。
4. 最后**重新**读取 `pending()`。即使检查通过，中途也可能有用户消息到达。测试的 `arrived` 分支就在 `stop()` 内模拟这件事。

打开[Go 参考实现](../go/learn/43_stopping.go)。故意把最后一行改成 `return blocked, nil`，只运行 `go test -v ./_work -run '^Test43PendingAtStop/arrived$'`。它会说检查通过了，队列里却已经有 `later`。函数返回值描述的是下一步要不要执行，不能只看最后一次检查的意见。

## 3　原版 DSH 在结束边界重新看队列

打开 [`turn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L367-L383) 中的停止分支。`step/end` 已经写完。没有待处理输入才派发 `agent/turn-stopping`，返回后再判断一次。对照 [`Stop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L281-L291) 和 [`steer`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L175-L186)。拒绝时新增的输入有钩子来源，目标是 `next-step`。它不会凭空创建第二个用户回合。

[`stopPayload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L350-L355) 的 `stop_hook_active` 在固定版本中恒为 `false`。原版在这里没有次数限制，自己写处理器必须让它最终能放行。Go 和 TS 的教学运行时另有统一的模型轮数预算，默认四次。在第四次持续阻止时会报告 `round_limit`，不会写入第五条请求。这个限制是课程差异。

沿 [Go 的 continueTurn](../go/harness/runtime.go) 到 [stopHook](../go/cmd/dsh/sdk_turn_hooks.go)，再看 [TS 的 turnStopping](../ts/sdk.ts)。写完 `step/end` 就清掉当前步骤指针，防止下一次进入时重复关闭同一步。回到仓库根目录，比较一次追加与永不放行两种情形。

```sh
npm run build
node --test --test-name-pattern='SDK turn hooks .*steer|SDK turn hooks .*exhaustion' tests/contract.mjs
```

## 进阶实作　按发生位置恢复检查事件

```sh
go run ./cmd/learn -deep 43
go test -overlay=./_deep43/overlay.json -v ./cmd/dsh -run '^TestDeep43([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep43_test.go)让 [observeHook](../go/cmd/dsh/sdk_turn_hooks.go) 对照日志验证位置。`UserPromptSubmit` 在开步之前，工具检查在助手给出调用之后，`Stop` 在步骤结束之后。三类都必须属于当前回合。只允许提交检查直接向本次开步追加提示，另外两种都应先有队列记录。

[42 输入检查还没结束，目录已经变了](42-propose.md) ← [全书目录](README.md) → [44 同一个孩子重新打开，旧回调还能送达吗](44-residency.md)
