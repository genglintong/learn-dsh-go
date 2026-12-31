# 248 一个会话退出时另一个提问怎么办

把商店助手开成两个会话。甲正在问用户要 CSV 还是 JSON，宿主迟迟没有回答。甲的收件箱里还有第二条请求。乙发起推理收到 401，账号退出。若把取消信号只绑在 HTTP 调用上，甲会怎样？

在 `go` 目录运行

```sh
go run ./cmd/learn 248
go test -v ./_work -run '^Test248'
```

在 `_work/248_signouttask.go` 补全 `CancelMember`。先读[用例](../go/learn/248_signouttask_test.go)，再对照[参考实现](../go/learn/248_signouttask.go)。

## 把取消范围从请求延伸到任务

等待用户回答时，甲的模型连接早已结束。它仍然是运行中的账号任务。先看 `running`，再核对当前使用的提供方。两项都匹配才发取消。无论触发与否，返回的待处理条数都应该等于输入值。

把另外一个会话改成使用 API Key。它和甲可能使用同名模型，却不由同一次退出管理。再让甲先完成工具调用，进入空闲状态。这时不应平白追加一条取消记录。

## 进阶实作　让退出穿过整个任务生命周期

```sh
go run ./cmd/learn -deep 248
go test -overlay=./_deep248/overlay.json -v ./internal/account -run '^TestDeep248'
```

在 `_deep248/watch.go` 重建 [`BindTask`](../go/internal/account/watch.go)，用[进阶测试](../go/internal/account/deep248_test.go)检查。

[Go 会话循环](../go/cmd/dsh/sdk_session.go) 为账号路线绑定整个轮次的上下文。授权服务把退出原因放进 `context.Cause`，工具等待者也能收到。处理完当前轮的失败记录后停止本次循环，避免紧接着取走下一封未处理的信。对照 [TypeScript 的账号任务](../ts/account.ts) 与 [会话循环](../ts/sdk.ts)，找到组合信号、释放报告、停止取件三处动作。

在仓库根目录运行下面的实验。它使用固定回复和回环服务，不需要真实登录。

```sh
npm run build
node --test --test-name-pattern="SDK account provider .* cancels pending" tests/contract.mjs
```

## 原版 DSH 的任务登记

[`isRunningAccountTask`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/account-tasks.ts#L7-L10) 查的是运行状态和最近请求上下文。[`cancelAccountTasks`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/account-tasks.ts#L17-L23) 发出带来源的取消，并保留收件箱。[`installAccountTaskCancellation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/account-tasks.ts#L35-L48) 在账号服务与任务注册表就绪时绑定报告。原版组件测试提供四个模拟任务，断言只有一个收到取消。课程 SDK 用两个独立的进程内会话复现等待、失效和重新唤醒，确认原来排队的一条与后来的新消息都得到处理。课程按固定提供方绑定轮次，多提供方在同一轮内切换仍需额外对照。

[247 额度不足为什么不能让用户重新登录](247-accountfailure.md) ← [全书目录](README.md) → [249 先把一行模型配置读对](249-catalogentry.md)
