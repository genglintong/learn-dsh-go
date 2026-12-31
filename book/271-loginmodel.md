# 271 登录后默认模型应该换成谁

刚登录账户，菜单里多了两个可用模型。要不要立刻把所有新对话切到账户模型？一位同事已配置 API 并希望继续用它。另一位没有 API 凭据，希望登录后直接开始。还有一位以前选了慢模型并关闭思考，他不想每次登录都重选。

在 `go` 目录运行

```sh
go run ./cmd/learn 271
go test -v ./_work -run '^Test271'
```

在 `_work/271_loginmodel.go` 补全 `LoginSelection`。先读[用例](../go/learn/271_loginmodel_test.go)，再对照[参考实现](../go/learn/271_loginmodel.go)。

## 把判断按成本和影响排序

先把输入写成一个只读快照。`configured` 表示有 API 凭据配置，`saved` 是原有默认选择，`models` 只放此次账户目录中的可用项。先做下面最上面一行，命中后就不再向下走。

| 判断 | 动作 | 写入次数 |
| --- | --- | --- |
| 已经配置 API 凭据 | 保留原默认 | 0 |
| 账户目录为空 | 报告当前无可用模型 | 0 |
| 原选择仍在这个账户目录里 | 保留模型及手工强度 | 0 |
| 以上都没有命中 | 选第一项并使用其建议强度 | 1 |

把 `api/shop` 和 `account/shop` 放在同一个例子里。只比较名字会让一个已经失效的 API 选择混过检查。再把旧模型放在目录第二行，确认程序不会仅因为排序改变就把它换掉。

## 进阶实作　接入登录后的默认模型决策

```sh
go run ./cmd/learn -deep 271
go test -overlay=./_deep271/overlay.json -v ./cmd/dsh -run '^TestDeep271'
```

在 `_deep271/sdk_model_host.go` 重建 [`initializeDefaultModel`](../go/cmd/dsh/sdk_model_host.go)，用[进阶测试](../go/cmd/dsh/deep271_test.go)检查。

## 什么证据能证明完全没写

进阶用例在临时目录使用合成配置和本地服务。在 [双端契约](../tests/sdk-default-model.mjs) 搜索 `initializes after login`，它跨四个进程检查默认值和文件原文。先有 API 配置，后撤掉它，接着指定另一个仍可用的账户模型及 `off`，最后让两个来源都无可用凭据。

从仓库根目录运行。新检出时先执行 `npm ci`。

```sh
npm run build
node --test --test-name-pattern='SDK model host .* initializes after login' tests/contract.mjs
```

完整文件比较能证明最终内容没有意外变化。是否真的调用过保存，还要看 [固定原版控制器的调用记录](../tests/controller-original.mjs)。

## 原版 DSH 怎样保护已有决定

[`hasProviderApiKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/catalog.ts#L94-L113) 先从设置找到非账户提供方的凭据引用，再询问凭据服务是否已有配置。[`initializeDefaultModel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/index.ts#L299-L310) 仅在必要时读取账户目录。确需持久化才等待 [`saveSelection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/index.ts#L307-L315) 完成。这里和上一章介绍的菜单查询共享模型分组。

[课程 TS 宿主](../ts/sdk-model-host.ts) 和 Go 通过显式的 `session/initializeDefaultModel` 演示这段逻辑。当前宿主检查受支持的环境引用。测试调用登录后动作，不需要打开真实的浏览器或使用自己的凭据。

[270 有一个提供方失联菜单还能用吗](270-picker.md) ← [全书目录](README.md) → [272 同名模型的两种强度能互借吗](272-choiceroute.md)
