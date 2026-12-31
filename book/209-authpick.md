# 209 缺少密钥与填错密钥有何不同

## 候选顺序正确，结果仍然可能选错

沿用上章挑好的目标。采购助手接受两种授权，先密钥再账号。最容易写出的循环是遇到任何错误都继续，直到找到能用的方式。这样会把“填错了，应该告诉调用者”改成“悄悄换另一种方式付费”。

在 `go` 目录运行

```sh
go run ./cmd/learn 209
go test -v ./_work -run '^Test209'
```

在 `_work/209_authpick.go` 补全 `ResolveChoice`。先读[用例](../go/learn/209_authpick_test.go)，再对照[参考实现](../go/learn/209_authpick.go)。

尝试从 `absent`、`invalid`、`api-key` 三种起点进入。第一种没有可用值，继续尝试账号。第二种已经有值，只是不能发送，必须停止。第三种已经满足请求，后面的候选即使有错也不应影响本次结果。把两项都改为缺失，最后仍然没有可用授权。

## 让实际组件走同一张表

在 `go` 目录执行

```sh
go test -count=1 -v ./internal/credentials -run '^TestRoutes$'
```

[路由测试](../go/internal/credentials/router_test.go) 的 29 个输入与 [原版组件对照](../tests/auth-scenario.mjs) 共用[同一张表](../tests/fixtures/routes.json)。`bad-deployment` 是第一项连接读取失败。`skip-broken-second` 则是第二项坏了，第一项仍能完成。注意这里的部署和授权值是两次不同的读取。构造候选时可以得知连接解析失败，只有尝试到它时才决定是否报告。

## 进阶实作　只解析用得上的凭据

```sh
go run ./cmd/learn -deep 209
go test -overlay=./_deep209/overlay.json -v ./internal/credentials -run '^TestDeep209'
```

在 `_deep209/router.go` 重建 [`Authorize`](../go/internal/credentials/router.go)，用[进阶测试](../go/internal/credentials/deep209_test.go)检查。

## 原版 DSH 在哪里停止

[`authorize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L153-L165) 看见当前候选无法解析就抛错，得到空结果才向后走。[`apiKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L216-L236) 选择请求头并规范化值。[`account`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L239-L254) 连同结果一起交出撤销信号与拒绝回调，调用方才能处理中途退出或远端拒绝。

[TS 的 authorize](../ts/deepseek-auth.ts) 与 [Go 的 Authorize](../go/internal/credentials/router.go) 都在读取前检查取消。测试用进程内的账号替身观察撤销，没有登录真实账号。SDK 的密钥专用入口单独用回环 HTTP 检查。

[208 服务地址换了一个端口怎么办](208-targetsite.md) ← [全书目录](README.md) → [210 两次同时修改会丢掉哪一次](210-recordcopy.md)
