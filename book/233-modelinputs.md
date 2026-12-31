# 233 接口说能收图片就一定能对话吗

目录保留了 `shop`，还要判断它能不能完成“看一张价签，回答总价”。图像是输入，回答是输出，Messages 是传输这些内容的协议。三件事由不同字段决定。只在模型名里找 `vision`，很容易把一条不能工作的位置放进选择器。

在 `go` 目录运行

```sh
go run ./cmd/learn 233
go test -v ./_work -run '^Test233'
```

在 `_work/233_modelinputs.go` 补全 `UsableInputs`。先读[用例](../go/learn/233_modelinputs_test.go)，再对照[参考实现](../go/learn/233_modelinputs.go)。

## 用一次失败读懂切片

先写一个只过滤输入的版本。传入 `image、audio、image、text`，你应该得到 `image、text`。现在保持输入不动，只允许模型输出语音。测试会失败，因为这条路线还需要能得到文字回答。

1. 先检查协议存在，并在显式给了输出列表时查找 `text`。
2. 省略输入字段时返回默认的 `text`。在 Go 里先用 `nil` 表示省略，再用 `[]string{}` 表示明确给了空列表。它们长度都等于零，用 `len` 做这一步会把两者混掉。
3. 遍历已声明的类型。只保留认识的两种，按首次出现顺序追加。再传一次只有 `audio` 的列表，应当得到空结果。

## 进阶实作　还要检查能否输出文字

```sh
go run ./cmd/learn -deep 233
go test -overlay=./_deep233/overlay.json -v ./internal/discovery -run '^TestDeep233'
```

在 `_deep233/listing.go` 重建 [`capabilities`](../go/internal/discovery/listing.go)，用[进阶测试](../go/internal/discovery/deep233_test.go)检查。

运行时手里是解码后的 `map[string]any`。检查键是否存在，才能继续区分没有给值与给了不合法的值。再试 `max_output_tokens = 1.5`。数字类型正确，生成上限却不能是半个 token。实际代码还会检查正数和 JavaScript 能精确表示的整数范围，防止两端把同一个值判成不同上限。

## 沿原版 DSH 的三道检查读

[`knownModalities`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L90-L97) 解释输入输出，[`capacity`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L98-L102) 单独验证容量。最后在 [`capabilitiesOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L172-L198) 看它怎样把协议支持和这些结果组合起来。对照 [TypeScript 目录解析](../ts/discovery.ts) 与 [共享的 modalities 用例](../tests/fixtures/directory.json)。遇到坏条目时，保留编号和“不支持”这个事实，让其他可用模型继续提供服务。能解析的条目还可能要求更高版本的客户端。

[232 同名模型的第二行能覆盖第一行吗](232-firstrow.md) ← [全书目录](README.md) → [234 旧客户端为什么看不见新模型](234-clientgate.md)
