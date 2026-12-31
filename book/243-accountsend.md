# 243 选中模型后为什么还要再取授权

目录打开时用户已经登录。选好 `store-chat` 后，用户在另一个窗口退出，随后才按发送。上次读取目录时拿到的授权还能代表这次请求吗？试着把“列表里见过它”当作唯一条件，观察退出场景会发生什么。

在 `go` 目录运行

```sh
go run ./cmd/learn 243
go test -v ./_work -run '^Test243'
```

在 `_work/243_accountsend.go` 补全 `AdmitCall`。先读[用例](../go/learn/243_accountsend_test.go)，再对照[参考实现](../go/learn/243_accountsend.go)。

## 一次请求的四个停靠点

先用四个结果测试调用顺序。未登录时返回需要登录，不进行推理。已登录但版本不够，返回请升级。允许选择但推理目的地已经变成其他来源时，不能把授权交出去。只有三项都通过才发请求。

基础题中的 `allowed` 是授权服务判断的结果。它不由模型自行填写。第 215 章已经有负责验证部署的宿主，这里直接使用那条边界。

## 进阶实作　让能力与凭据属于同一次调用

```sh
go run ./cmd/learn -deep 243
go test -overlay=./_deep243/overlay.json -v ./internal/account -run '^TestDeep243'
```

在 `_deep243/provider.go` 重建 [`Prepare`](../go/internal/account/provider.go)，用[进阶测试](../go/internal/account/deep243_test.go)检查。

打开 [浏览器授权测试](../go/internal/account/browser_test.go)，沿 `TestBrowserGrant/accept` 看一次完整的本机回环过程。登录交换成功后，同一个账号服务交给 `NewProvider`，先查询目录再准备 Messages 请求。让这份授权收到拒绝，再读目录，选择器应当变空。运行下面的命令，检查用例没有要求你复制个人凭据。

```sh
go test -race ./internal/account -run '^(TestBrowserGrant|TestDeep243Prepare)$'
```

## 原版 DSH 在什么时候取凭据

[`prepareCall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L50-L54) 先取得本次连接并执行准入。[`requestCredential`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts#L34-L42) 限定账号计费和目的地，[`resolveAuth`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts#L48-L56) 把单次授权连同错误回调交给适配器。课程 [TypeScript 的 prepare](../ts/account-provider.ts) 和 Go 每次推理都会重新检查。两端 SDK 还提供宿主环境注入入口，方便在隔离的子进程里验证，浏览器回环测试则直接复用服务。两个入口的验证范围要分开，前者没有实际访问登录网站。

[242 网络超时与缓存过期为什么要分开](242-accountoptions.md) ← [全书目录](README.md) → [244 选择器应该拿到哪些字段](244-modelpicker.md)
