# 270 有一个提供方失联菜单还能用吗

商店助手接了两个模型来源，一个走 API，一个走账户。账户今天没登录，旁边的 API 仍然能回答问题。页面要是等到两个目录都给出模型才出现，下拉菜单就会无缘无故消失。先把目录返回值拆成三类。

在 `go` 目录运行

```sh
go run ./cmd/learn 270
go test -v ./_work -run '^Test270'
```

在 `_work/270_picker.go` 补全 `PickerGroups`。先读[用例](../go/learn/270_picker_test.go)，再对照[参考实现](../go/learn/270_picker.go)。

## 空、成功和失败分别画在哪里

交给练习的整数表示已经通过兼容性检查的模型数。负数和缺少记录用来模拟加载失败。列表规定展示顺序。若用一个映射同时保存结果和顺序，同一个例子每次运行时菜单都可能不一样。

| API | 账户 | 展示组 | 故障区 |
| --- | --- | --- | --- |
| 2 | 1 | API、账户 | 无 |
| 2 | 0 | API | 无 |
| 2 | 查询失败 | API | 账户 |

先写遇到第一个错误就返回的版本，把错误放在最前面。后面的正常模型丢了。改成逐个记下失败，再继续处理剩下的来源。这里的零只说明当前没有可选模型，仅凭这个数字不能诊断用户究竟有没有登录。

## 进阶实作　区分空目录与目录失败

```sh
go run ./cmd/learn -deep 270
go test -overlay=./_deep270/overlay.json -v ./cmd/dsh -run '^TestDeep270'
```

在 `_deep270/sdk_model_host.go` 重建 [`choices`](../go/cmd/dsh/sdk_model_host.go)，用[进阶测试](../go/cmd/dsh/deep270_test.go)检查。

## 真实目录的四份结果

打开 [宿主测试模型](../go/cmd/dsh/sdk_model_host_test.go)。API 用本地模型表，账户用回环 HTTP 服务。两个来源都提供 `shop`。进阶测试要看到两个独立组，API 只允许 `off`，登录后的账户则可以给出建议强度。不要在提供方之间按模型名全局去重。

在 [TS 的 choices](../ts/sdk-model-host.ts) 里按顺序找四个字段。`default` 记录部署默认，可能暂时不在可选列表。`groups` 放有内容的组，`routableProviders` 从这些组的标识得到，`failures` 保存独立的查询失败。课程不向菜单返回原始 HTTP 错误或请求凭据。

## 原版 DSH 在还没有会话时怎么做

[`modelCatalog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/index.ts#L321-L324) 是宿主入口。[`buildModelCatalog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/catalog.ts#L19-L36) 并行访问已注册的提供方，先列模型，再逐项解析模型能力。最后看 [`routableProviders`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/catalog.ts#L54-L71) 与失败项如何组装。原版从注册表发现提供方，课程显式接入官方 API 与账户，依次取目录，描述性错误压缩为固定分类。

[原版控制器实验](../tests/controller-original.mjs) 使用真实控制器和可控制的目录依赖。试着找到把一方目录置为不可读的地方。只有这一方进入失败列表，另一方仍可选，这才是本章的验收点。

[269 第一次保存失败会堵住第二次吗](269-saveticket.md) ← [全书目录](README.md) → [271 登录后默认模型应该换成谁](271-loginmodel.md)
