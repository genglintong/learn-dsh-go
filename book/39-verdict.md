# 39 三次检查给出不同意见，听谁的

模型提出 `write("note","draft")`。第一个检查要求找人批准，第二个发现格式错误，第三个允许写入。终端要不要弹出确认框？如果把每个处理器的返回值都赋给同一个 `decision`，是谁最后运行，谁就说了算。

这会把格式错误吞掉。我们需要把三个问题分开。能不能执行，应该给什么理由，还要把哪些提示传下去？这一章只处理判定。下一章才碰文件。

## 1　在三张纸上分别记结论、理由和提示

在 `go` 目录运行，先读 [Test39](../go/learn/39_verdict_test.go)，再打开 `_work/39_verdict.go`。

```sh
go run ./cmd/learn 39
go test -v ./_work -run '^Test39([^0-9]|$)'
```

保留测试的输入次序，先跑一次。用下面四行手算。`block` 是旧格式的阻止，`deny` 是特定事件的拒绝。

| 处理器刚返回 | 最强要求 | 能解释当前要求的理由 | 已收集的提示 |
| --- | --- | --- | --- |
| `ask`，请人检查 | 询问 | 请人检查 | audit |
| `block`，格式错误 | 拒绝 | 格式错误 | audit、lint |
| `deny`，测试失败 | 拒绝 | 格式错误、测试失败 | audit、lint、test |
| `allow` | 拒绝 | 格式错误、测试失败 | audit、lint、test |

把第二行移到末尾再算一次。结论仍然是拒绝，理由的顺序变了。第一行的理由不能放进拒绝文案，否则用户会以为点一次批准就能消除格式错误。

在 `MergeReviews` 里逐步替换错版函数体。

1. 用局部变量 `rank` 表示已见过的最强要求。把不阻止、询问、拒绝映射为 0、1、2。级别只存在于合并器里。
2. 每轮先记非空的 `Hint`。即使本条意见更弱，它也能提供有用的上下文。别在记录前就 `continue`。
3. 弱于当前要求就跳过理由。更强时把旧理由切片重置为 `nil`。同级时按顺序追加。
4. 循环结束后再用 `strings.Join(reasons, "\n\n")` 拼理由。不给零级意见填理由。

对照[Go 参考实现](../go/learn/39_verdict.go)。把第三个处理器换成 `allow`，再把第二个删掉。现在检查者只剩 `ask` 和 `allow`，主机应该收到一次询问。

## 2　原版 DSH 怎样把外部命令变成一次判定

先顺着 [`runPoint`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L146-L175) 走。假设触发点是 `PreToolUse`，匹配对象是工具名 `write`。只执行配置中命中的处理器。每个命令从标准输入读取一份 JSON，包含会话、工作目录、工具名、参数和调用 ID。命令来自显式加载的本地配置。练习用临时目录和固定命令，不让模型提供检查脚本。

再跟到 [`parseHookOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hook-protocol/src/codec.ts#L59-L78)。退出码为 2 时，用标准错误作为阻止理由。成功退出时才解读标准输出里的结构化结果。用这两份**输出**做一次对比。

```json
{"decision":"block","reason":"format"}
```

```json
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"format"}}
```

两者都能阻止这次写入。把第二份里的触发点改成 `PostToolUse`，拿给前置检查时这一段就不生效。不要用顶层 `{"decision":"deny"}` 代替它。旧的顶层只识别 `approve` 与 `block`。

跟着 [`rank`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hook-protocol/src/merge.ts#L35-L52) 和 [`mergeHookOutputs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hook-protocol/src/merge.ts#L62-L91) 看原版如何按级别取理由。原版单独保留许可和无意见，也收集停止意图等信息。Go 的 `sdkHookMerge` 把无需额外动作的情况合并在一起。即便检查允许，后续的权限或文件版本检查仍可以拒绝。收集了提示也不代表每个触发点都会把它送给模型。前置工具检查在这里处理拒绝和询问。

## 3　从最终错误倒查是哪一次检查

[`appendHookResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hook-protocol/src/events.ts#L92-L104) 持久化的是单个命令的结论。看见 `ask → block → allow` 三行时，先按 `handlerId` 把 `hook/invoked` 与 `hook/result` 配对，再按最强要求算出最终结果。工具调用 ID、处理器 ID 和用户审批 ID 属于三件不同的事。

Go 从 [runHooks](../go/cmd/dsh/sdk_approval.go) 进入，TypeScript 从 [SDKApproval.runPoint](../ts/sdk-approval.ts) 进入，各自运行命令。从仓库根目录复做一次无网络的审批往返。这里的模型用回环服务，处理器实际运行。

```sh
npm run build
node --test --test-name-pattern='SDK project .*gates a patch|SDK post .*merges reasons' tests/contract.mjs
```

检查三个信号。用户拒绝后旧文件未改，批准只放行一次，两个同级阻止理由之间保留一个空行。Go 使用标准库正则，TS 使用 JavaScript 正则。这里用的匹配表达式在两种实现里含义一致。

## 进阶实作　保留获胜级别的理由

```sh
go run ./cmd/learn -deep 39
go test -overlay=./_deep39/overlay.json -v ./cmd/dsh -run '^TestDeep39([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep39_test.go)把 `ask → block → allow → deny → ask` 喂给真正的 `sdkHookMerge.add`。只剩两个拒绝理由，三条提示都在。把 `m.reasons = nil` 移到同级分支再跑，观察哪条理由消失了。

[38 谁能接手会话](38-lease.md) ← [全书目录](README.md) → [40 检查拒绝了，文件为什么还在](40-redact.md)
