# 229 按下退出后还要等网络吗

## 服务暂时不可用，退出按钮还能用吗

用户点了退出，本机能立刻清除授权，但远端第一次登出请求返回 503。如果界面等待每一次重试都结束，本机的退出就会被网络拖住。另一种错误是直接丢掉远端任务，让服务没有机会收到本次退出。

先把时间顺序写下来。阻止新的账号请求，处理正在进行的登录，移除本机授权，启动后台登出，通知仍在使用旧授权的请求停止。界面随后可以显示已退出。后台任务另有存活期，能够在宿主关闭时结束。

在 `go` 目录运行

```sh
go run ./cmd/learn 229
go test -v ./_work -run '^Test229'
```

在 `_work/229_revokebackoff.go` 补全 `LogoutSchedule`。先读[用例](../go/learn/229_revokebackoff_test.go)，再对照[参考实现](../go/learn/229_revokebackoff.go)。

## 重试三次到底发几次

设基础间隔为 10 毫秒。`attempt` 表示已经发了几次。第一次直接发，等待为零。第一次失败等 10 毫秒，第二次失败等 20 毫秒，第三次失败等 40 毫秒。四次都已发过，返回负一表示结束。把上限改成零，仍允许立即发起第一次。

在阅读器选第二次重试。若得到 40，检查是否把第一次立即发送也计算进了指数。再选用尽预算，检查有没有先计算一个永远用不到的巨大等待量。

## 进阶实作　限制远端登出的重试次数

```sh
go run ./cmd/learn -deep 229
go test -overlay=./_deep229/overlay.json -v ./internal/account -run '^TestDeep229'
```

在 `_deep229/account.go` 重建 [`revoke`](../go/internal/account/account.go)，用[进阶测试](../go/internal/account/deep229_test.go)检查。

[Go 服务](../go/internal/account/account.go) 的 `revoke` 在等待和发请求时都观察宿主上下文。读取本章测试，模拟服务只让第二次请求成功。第一轮应在两次后停下。第二轮一直失败，最多再发三次。关闭宿主后继续调用也不应再增加计数。

```sh
go test -v ./internal/account -run '^TestDeep229Revoke$'
```

对照 [TypeScript 的退出流程](../ts/account.ts)。显式退出才需要通知远端。服务已经拒绝旧授权时，只要清理匹配的本地记录，并发出过期事件，不能再次启动一组登出重试。

## 原版 DSH 把重试交给谁

[`signOut`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L579-L598) 把本机删除与后台请求安排在不同的完成路径。[`publishSignedOut`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L711-L716) 替换旧一轮的取消源。[`revokeAccount`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/logout.ts#L21-L38) 限制远端的重试和等待。原版还会把同时发起的退出合并到同一个进行中的结果。课程串行处理两次退出，后一个看到空记录，不会重复发送登出。

[228 界面没来得及读的事件去了哪里](228-watchpriority.md) ← [全书目录](README.md) → [230 打开用量页前最后一次检查什么](230-hostsession.md)
