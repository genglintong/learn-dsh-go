# 247 额度不足为什么不能让用户重新登录

一轮推理没有完成，客户端提示用户重新登录。用户照做，第二次仍然失败。检查服务端才发现额度耗尽。把所有失败都翻译成登录失效，会让用户做一遍毫无帮助的操作，还可能中断另一个正在工作的会话。

在 `go` 目录运行

```sh
go run ./cmd/learn 247
go test -v ./_work -run '^Test247'
```

在 `_work/247_accountfailure.go` 补全 `AccountResult`。先读[用例](../go/learn/247_accountfailure_test.go)，再对照[参考实现](../go/learn/247_accountfailure.go)。

## 让错误带两个结果

让函数同时返回展示给用户的原因和“是否拒绝当前授权”的布尔值。先按下面顺序写测试，再实现分支。

1. 先检查本次授权是否已撤销。旧请求返回 401 时，已经有别的操作处理了退出，不能重复删除。
2. 再看统一后的错误类型。HTTP 402 和已经建立的事件流里的额度错误都可能映射到 `QUOTA`。两种输入都应该保留登录状态。
3. 当前授权仍有效却收到了 401，才把它标记为无效。429 限流和 403 权限问题各自返回原错误。

## 进阶实作　分开错误名称与撤销动作

```sh
go run ./cmd/learn -deep 247
go test -overlay=./_deep247/overlay.json -v ./harness -run '^TestDeep247'
```

在 `_deep247/messages_account.go` 重建 [`accountError`](../go/harness/messages_account.go)，用[进阶测试](../go/harness/deep247_test.go)检查。

读 [Go 的 accountRequest](../go/harness/messages_account.go)，找到进入 `accountError` 之前的撤销检查和它之后的 `Reject`。实际请求还要更新失败事件的末块，否则调用者看到的错误和重放日志里的错误会不同。[TypeScript 的 completeRequest](../ts/messages.ts) 在捕获流错误时完成这件事。

## 用原版 DSH 的失败顺序验收

[`onRequestError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts#L53-L69) 把提供方的专用规则集中在授权回调内。已经退出时使用 [`signedOutMidRequest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts#L43-L47)，适配器通过 [`auth.onRequestError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L180-L189) 交回映射后的错误。读 [listing, quota, rejection and sign-in 测试](../tests/sdk-account-provider.mjs)，按顺序数正常、HTTP 额度不足、事件流额度不足和 401 共四次推理。第五次调用必须在本地报告需要登录。即使宿主同时还有 API Key，也不能产生第五次推理请求。

[246 同一段工具增删历史怎样发给不同模型](246-toolroute.md) ← [全书目录](README.md) → [248 一个会话退出时另一个提问怎么办](248-signouttask.md)
