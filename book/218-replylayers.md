# 218 为什么网络成功仍可能登录失败

## 状态码是 200，为什么界面仍然要退出

现在服务能接收请求了。做一次极小的故障实验，让 HTTP 状态保持 200，只换业务响应。第一份数据的外层码和业务码都是零。第二份只将业务码改成 1。第三份把外层码改成 40003。只检查 HTTP 就会把三次都显示成成功。

在 `go` 目录运行

```sh
go run ./cmd/learn 218
go test -v ./_work -run '^Test218'
```

在 `_work/218_replylayers.go` 补全 `PlatformReply`。先读[用例](../go/learn/218_replylayers_test.go)，再对照[参考实现](../go/learn/218_replylayers.go)。

## 从外向内逐层解释

1. 先看网络结果。收到 401 时，只有带了账号授权的请求才有理由让这份授权失效。未登录时发出的初始化请求遭到拒绝，不能顺便删除别的登录。
2. 成功读到返回体后再看外层码。带授权的请求遇到 40003 要报告过期。把 HTTP 改到 500，最先确定的网络失败优先。
3. 最后要求外层和业务码都为零，才允许读取内层数据。查看测试里的 `signed` 布尔量，它比把所有 401 都解释成过期多保留了一点请求上下文。

在阅读器里依次选择业务拒绝、登录过期、匿名拒绝。三种结果应是 `protocol`、`expired`、`network`。下一层可以按分类处理，无需知道服务端的错误正文。

## 进阶实作　解开两层响应并检查必填状态

```sh
go run ./cmd/learn -deep 218
go test -overlay=./_deep218/overlay.json -v ./internal/account -run '^TestDeep218'
```

在 `_deep218/platform.go` 重建 [`envelope`](../go/internal/account/platform.go)，用[进阶测试](../go/internal/account/deep218_test.go)检查。

练习函数已经收到了数字，真正的响应可能根本没有数字。试把 Go 结构里的两个 `*int` 都换成 `int`，缺字段就会自动填零。`TestDeep218Envelope` 恰好能抓住这个问题。恢复指针，先查是否存在，再解引用，最后只返回 `biz_data`。

继续看同文件的 `request`。最多读取 65537 字节，最后一个字节用于判断有没有超过 65536 字节的上限。[TypeScript 请求实现](../ts/account-platform.ts) 逐块累加长度，超过限制立即停止读取。两个实现都禁止自动跟随重定向。

## 原版 DSH 的失败边界

从 [`platformRequest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L193-L210) 看到达服务之前和收到响应之后的分支。[`AccountUnauthorizedError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L228-L237) 只在能确认授权拒绝时产生。最后到 [`biz_code`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L237-L249) 确认业务失败不会被透传为一份正常资料。课程用稳定的错误值隔离底层 HTTP 信息，并在账号层决定是否要退出。

[217 账号层覆盖了哪些请求字段](217-fieldscope.md) ← [全书目录](README.md) → [219 连续点两次登录会发生什么](219-onebrowser.md)
