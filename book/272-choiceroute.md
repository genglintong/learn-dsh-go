# 272 同名模型的两种强度能互借吗

菜单上有两行 `shop`。第一行显示 API，思考功能关闭。第二行显示账户，允许选择高强度。用户在第二行点了高强度，网络请求发出前又切到了第一行。服务端要是只检查“菜单里有 shop”就接受，会发生什么？

在 `go` 目录运行

```sh
go run ./cmd/learn 272
go test -v ./_work -run '^Test272'
```

在 `_work/272_choiceroute.go` 补全 `ValidateChoice`。先读[用例](../go/learn/272_choiceroute_test.go)，再对照[参考实现](../go/learn/272_choiceroute.go)。

## 把试探性请求挡在状态改变前

第一步把 `provider` 与 `model` 当作一个地址。逐行找完全相等的组合，注意大小写。第二步只看这一行允许的强度。缺省时留给模型适配器决定，明确给出就必须命中。第三步才构造即将使用的连接。

试着把每个模型的强度并成一个集合。原本不允许思考的 API 也会接受 `high`。试着不校验模型名，只读提供方配置。一个已经从菜单消失的旧模型会再次变得可选。

## 进阶实作　把可选模型绑定到正确的提供方

```sh
go run ./cmd/learn -deep 272
go test -overlay=./_deep272/overlay.json -v ./cmd/dsh -run '^TestDeep272'
```

在 `_deep272/sdk_model_host.go` 重建 [`makeChoice`](../go/cmd/dsh/sdk_model_host.go)，用[进阶测试](../go/cmd/dsh/deep272_test.go)检查。

## 为什么绑定函数接受一个布尔参数

在 [Go 宿主](../go/cmd/dsh/sdk_model_host.go) 找到两处 `makeChoice`。主动选择时要求模型仍在当前公开目录。重开旧会话时，历史上真实出现的模型可能暂时没有列出，恢复程序仍需要理解其路由。能恢复一条记录并不保证接下来的服务请求会被接受。

运行进阶测试，检查 `shop` 在两个提供方里拿到的是不同的连接对象。再读 [回环测试](../tests/sdk-default-model.mjs) 中的 `changes providers`。它分开统计两个服务收到的请求，并且只比较认证头是否属于预期来源，测试产物不需要保存头的内容。

```sh
go test -v ./cmd/dsh -run '^TestDeep272Binding$'
```

## 原版 DSH 怎样决定能否选中

先看 [`modelAvailable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/catalog.ts#L80-L85) 按提供方和完整模型名查注册表。[`requireModel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L439-L445) 把不可用翻译成会话层错误。[`resolveCallConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L166-L180) 位于选择事件之前，负责校验包括强度在内的调用参数。无效请求返回 `session/model-unavailable`，不能在会话里留下选择事件。

对照 [TS 的 bind](../ts/sdk-model-host.ts)，看看失败在哪一层被归类，再回到 [会话入口](../ts/sdk.ts) 确认赋值发生在校验之后。这里验证官方 API 和账户两条课程路由，其他提供方可能拥有不同的强度集合。

[271 登录后默认模型应该换成谁](271-loginmodel.md) ← [全书目录](README.md) → [273 请求正在路上还能切换模型吗](273-nextadapter.md)
