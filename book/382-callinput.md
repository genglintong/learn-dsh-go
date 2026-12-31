# 382 工具参数解析失败时原样保留什么

模型提出一次工具请求，参数为 `[1e400]`。它符合 JSON 数字语法，但转成双精度数会溢出。显示成 `[null]` 会误导排障者。

在 `go` 目录运行

```sh
go run ./cmd/learn 382
go test -v ./_work -run '^Test382'
```

在 `_work/382_callinput.go` 补全 `ToolArgument`。先读[用例](../go/learn/382_callinput_test.go)，再对照[参考实现](../go/learn/382_callinput.go)。

## 动手跟一次状态变化

1. **处理无参数特例**。找到 `if raw == ""`。没有提供参数时显示空对象。JSON 的 null 是合法值，不能和空串用相同方式替换。
2. **解析完整 JSON 值**。找到 `if err := json.Unmarshal`。超出浮点数可表示范围的值即使语法合法也不能可靠显示。解析失败时继续保留原始输入。
3. **展示这次调用**。找到 `return value`。输出投影只负责呈现，不能因为参数能够解析就直接调用工具。工具层仍需独立验证权限和形状。

## 原版 DSH 在哪里做这件事

- [`parseArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L155-L160) 空串单独表示无参数对象，其他输入再尝试作为 JSON 值解析。
- [`nonFinite`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L157-L169) 遍历嵌套值识别无法表示的数字，避免序列化时把它们冒充为空值。
- [`tool_call`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L293-L300) 输出工具名、调用标识和输入投影，调用展示与真正的执行分开。

## 进阶实作　不要把超大数字显示成空值

```sh
go run ./cmd/learn -deep 382
go test -overlay=./_deep382/overlay.json -v ./internal/headless -run '^TestDeep382'
```

在 `_deep382/bound.go` 重建 [`arguments`](../go/internal/headless/bound.go)，用[进阶测试](../go/internal/headless/deep382_test.go)检查。

依次输入空串、`null`、`[3]`、未闭合对象和超大数字。Go 解码到 `any` 时溢出会报错，TS 需要主动检查有限数。两边都保留无法可靠解析的原字符串。

对照 [TypeScript 的 `argumentsOf`](../ts/headless-output.ts) 和 Go 的 `arguments`，区分无参数、合法标量、坏 JSON 和溢出的数值。

[381 答案还没完成怎样先看到一小段进度](381-livedelta.md) ← [全书目录](README.md) → [383 一条消息里哪些块能成为最终答案](383-answertext.md)
