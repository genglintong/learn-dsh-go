# 40 检查拒绝了，文件为什么还在

`note` 原来不存在。一次请求结束后，SDK 报 `HOOK_BLOCKED`。有人立刻建议再写一次。先暂停。这个错误发生在磁盘改变之前，还是之后？

[第 37 章](37-outcome.md)里，我们连结果都没有。这里手里有一个明确的错误，但仍不能据此推断文件没变。

## 1　复现一条成功写入的错误结果

在 `go` 目录运行，先读 [Test40](../go/learn/40_redact_test.go)，再打开 `_work/40_redact.go`。

```sh
go run ./cmd/learn 40
go test -v ./_work -run '^Test40([^0-9]|$)'
```

先看 `Test40Effect/post`。它在临时目录里创建真文件。检查函数拿到 `ok`，要求把结果换成 `check again`。写入函数同时返回了路径和差异。错版只改 `result.Text`，于是同一条消息一边叫用户检查，一边还带着原始成功详情。

把一个调用画成四个时点，再看这张表。

| 场景 | 进入工具体 | 检查器看见 | 最后交付 | 磁盘 |
| --- | --- | --- | --- | --- |
| pre | 否 | 前置拒绝 | `HOOK_DENIED` | 无文件 |
| post | 是 | 写入成功 | `HOOK_BLOCKED` | draft |
| allow | 是 | 写入成功 | 成功，保留差异 | draft |
| cancel | 是 | 写入成功，检查中取消 | `ABORTED` | draft |
| failed | 是 | 工具自身失败，检查中取消 | `FS_NOT_FOUND` | 无文件 |

不要在前置拒绝时直接 `return`。这组场景里前置拒绝也需要接受事后检查。按如下次序改 `ReviewWrite`。

1. 先创建前置拒绝结果，只有得到许可才调用 `write()`。这样能用同一个局部变量表示两条路径的交点。
2. 把工具**对外展示的文本**送进 `inspect`。检查器没有拿到能改文件的回调。功能由参数类型约束。
3. 若拿到纠正意见，用新的 `harness.ToolOutput` 装它，写 `HookError / HOOK_BLOCKED`。丢弃原结果的路径、差异和其他成功信息。
4. 回调可能阻塞。返回后检查 `ctx.Err()`。只把尚未失败的结果改成取消，工具原有的具体错误要保留。

对照[Go 参考实现](../go/learn/40_redact.go)。请把第 4 步移到 `inspect` 前面。`cancel` 测试会让你亲眼看见，进入检查时有效的上下文，在退出时可能已经失效。

## 2　原版 DSH 把检查放在哪里

读 [`prepare`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L259-L298)。跟着 `denial` 那条分支走，记下返回的是 `post-result`。接着打开 [`complete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L425-L452)，它先区分已经定案的结果和仍需后处理的结果。并非所有管道错误都会经过这个钩子。

[`postToolPayload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L347-L352) 比前置输入多出 `tool_response`。它是投影后的文本，可能是成功提示，也可能是错误文本。[`PostToolUse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L255-L270) 遇到拒绝时给出纠正意见。[`postExecute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L576-L591) 用这段反馈构造新的失败结果，原文件工具没有收到撤销命令。之后 `complete` 还检查一次取消状态。

从 [Go 协调者](../go/harness/runtime.go) 的 `settle` 跟到 [sdkHookDecision.review](../go/cmd/dsh/sdk_approval.go)，再回到 [writeToolResult](../go/cmd/dsh/sdk_tools.go)。另一条实现从 [TS 的 commit](../ts/runtime.ts) 进入 [afterTool](../ts/sdk-approval.ts)。观察两处读取者。SDK 事件上不再有成功的 `meta`。下一次请求的 `tool_result` 标了错误，正文只有纠正意见，不自动加 `Error:` 前缀。

## 3　用独立证据决定是否重试

在 `go` 目录执行。这个实验会启动一个 Go SDK 子进程、一个回环模型和由测试写入的固定 Bash 检查命令。只访问新建的临时工程。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestReviewBoundary$'
```

先打开[检查配置](../go/cmd/dsh/sdk_review_flow_test.go)。后置命令亲自读取 `note`，文件里确实有 `draft` 才输出拒绝。第二次模型请求中，检查文件仍在，模型拿到 `review first`。一个回合有三步，最后一步的来源留到第 43 章解释。

再查[共享实验](../tests/contract.mjs)中的 `blocks a result after commit`。同一会话紧接着 `edit` 成功，说明本次写留下的观察记录也在。若重启，旧消息可回放，观察必须重新建立。若目标是阻止写入，应把约束放到工具执行之前。事后过滤只能影响接下来公开的结果，无法撤销副作用或抹去先前的调用参数。

## 进阶实作　隔离成功结果和纠正反馈

```sh
go run ./cmd/learn -deep 40
go test -overlay=./_deep40/overlay.json -v ./cmd/dsh -run '^TestDeep40([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep40_test.go)在真实 `sdkHookDecision.review` 上验证三种等级。先让 `ask` 也生成拦截结果，再运行测试。后置阶段只要没有拒绝，就应让结果通过。对照上一章，`ask` 在前置阶段才可能发起审批。

[39 三次检查给出不同意见，听谁的](39-verdict.md) ← [全书目录](README.md) → [41 哪一条提示能进入下一次请求](41-hints.md)
