# 227 旧请求被拒绝为什么不能踢掉新登录

## 第一次请求在第二次登录之后才返回

画三条时间线。第一条属于店员的登录操作，第二条属于正在进行的推理请求，第三条属于本地凭据记录。第 1 轮发出推理请求。店员重新登录，第 2 轮覆盖原记录。随后，第 1 轮收到拒绝。若错误处理只有一行无条件删除，刚刚成功的登录也会被清掉。

在 `go` 目录运行

```sh
go run ./cmd/learn 227
go test -v ./_work -run '^Test227'
```

在 `_work/227_grantturn.go` 补全 `RejectGeneration`。先读[用例](../go/learn/227_grantturn_test.go)，再对照[参考实现](../go/learn/227_grantturn.go)。

## 拒绝应当指向哪一份记录

把第 1 轮写在请求出发的位置。比较第 2 轮和记录是否相同，要求两个判断都通过，才让这一条拒绝影响当前状态。

先试只判断 `stillSame`。选择重新登录，练习专门保留了记录相同的条件。即使内容恰好相同，旧一轮获得的删除权限也已经过去。再试只比较代数。选择记录已换，代数一致也不能说明底层记录仍是请求发出时的那一份。

阅读器用整数表示一轮的寿命。Go 的真实实现用一个可以取消的上下文代替整数。请求离开宿主之前，它捕获当时的上下文和记录。收到拒绝时，执行的是闭包里这份检查。

## 进阶实作　检查当前授权与请求时的快照

```sh
go run ./cmd/learn -deep 227
go test -overlay=./_deep227/overlay.json -v ./internal/account -run '^TestDeep227'
```

在 `_deep227/account.go` 重建 [`matches`](../go/internal/account/account.go)，用[进阶测试](../go/internal/account/deep227_test.go)检查。

读 [Go 的 remove](../go/internal/account/account.go)，找两次调用 `matches` 的位置。第一次在取消当前尝试之前，防止无关拒绝打断新的登录。第二次在等待之后，避免刚提交成功的记录被旧拒绝删除。主动退出没有提供旧快照，服务应当处理用户此刻看见的登录。

```sh
go test -race -count=10 ./internal/account -run '^TestDeep227Generation$'
```

接着看 [TypeScript 的 resolveRequestCredential](../ts/account.ts)，找到拒绝闭包捕获的信号。共用实验把旧访问对象保留到下一轮，先调用旧对象的拒绝，再确认授权还在。

## 原版 DSH 也做两次核对

[`reject`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L481-L495) 捕获发出时的授权。[`rejectToken`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L378-L383) 先把它与现有授权比较，[`expireCredential`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L385-L399) 在清理流程里核对生命周期与签发来源。原版的第一道检查依靠记录内容，课程还捕获了发出时的生命周期。即使重新登录后拿到完全相同的内容，课程也会丢弃旧回调。

[226 一条坏通知会拖垮整个列表吗](226-noticeroute.md) ← [全书目录](README.md) → [228 界面没来得及读的事件去了哪里](228-watchpriority.md)
