# 244 选择器应该拿到哪些字段

选择器上应该出现一个名为“商店模型”的条目，用户点击时实际发送的是 `shop`。后来服务端删掉了显示名。如果前端既拿显示名做标题又拿它做请求编号，它会失去选项，或者把一串翻译后的文字发给推理服务。

在 `go` 目录运行

```sh
go run ./cmd/learn 244
go test -v ./_work -run '^Test244'
```

在 `_work/244_modelpicker.go` 补全 `PickerRows`。先读[用例](../go/learn/244_modelpicker_test.go)，再对照[参考实现](../go/learn/244_modelpicker.go)。

## 分开编号、显示名和能力

让 `PickerRows` 只接收已经可选的条目。不要让它自己决定最低版本。第一步判断当前是否有授权。第二步逐条复制，保留 `ID`，用编号补齐缺失的 `Name`。最后才给没有声明生成上限的项填默认值。把两项的顺序反过来跑一遍，检查显示顺序仍然跟服务端一致。

试着直接给传入的切片元素赋值。结果看似正确，测试最后一个断言却会失败，下一位消费者再也分不清名字来自哪里了。基础题的 `for _, m := range offered` 复制了结构体。结构体中如果再包含切片，改动内部元素时还要考虑底层数组的共享。

## 进阶实作　从账号目录返回公开元数据

```sh
go run ./cmd/learn -deep 244
go test -overlay=./_deep244/overlay.json -v ./internal/account -run '^TestDeep244'
```

在 `_deep244/provider.go` 重建 [`Directory`](../go/internal/account/provider.go)，用[进阶测试](../go/internal/account/deep244_test.go)检查。

运行时用白名单构造选项。[回环测试](../tests/sdk-account-provider.mjs) 中窗口 8700 被覆盖成 12000，默认生成上限仍为 1234，说明来自同一个 [配置样例](../examples/account.patch.yml)。检查 [TypeScript 的 list](../ts/account-provider.ts)，确保没有把内部连接信息一起展开到返回值。退出后重读要得到 `[]`，Go 的空切片和 nil 切片在 JSON 里的结果不同。

## 原版 DSH 的选择器与调用者

在 [`discoverModels`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts#L117-L123) 中，只对当前已授权的账号返回选项。[`catalogModelInfo`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts#L47-L56) 负责名称、说明、模态和标签，[`modelInfo`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts#L64-L84) 另行提供执行能力。课程为观察方便，在 `lesson-controller` 里增加 `models/list`，把两部分公开字段放在一个结果中。它是教学入口，不能当作原版最小 SDK 自带的 RPC 方法。

[243 选中模型后为什么还要再取授权](243-accountsend.md) ← [全书目录](README.md) → [245 同一张图片换账号后还能复用吗](245-fileowner.md)
