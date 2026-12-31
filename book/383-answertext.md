# 383 一条消息里哪些块能成为最终答案

第一条消息说正在查询，第二条消息把“余”和“七件”分成两块。最后一条只含工具调用。直接取最后一条消息就会丢掉答案。

在 `go` 目录运行

```sh
go run ./cmd/learn 383
go test -v ./_work -run '^Test383'
```

在 `_work/383_answertext.go` 补全 `VisibleAnswer`。先读[用例](../go/learn/383_answertext_test.go)，再对照[参考实现](../go/learn/383_answertext.go)。

## 动手跟一次状态变化

1. **只抽取正文块**。找到 `if b.Kind == "text"`。同一条消息可以有正文、工具请求与其他进度。选取正文并按出现顺序拼接，不另加空格。
2. **只用非空正文替换**。找到 `if text !=`。后面的消息可能只带工具调用，不能把上次已经得到的有效回答覆盖成一个空串。
3. **进度和终值分开**。找到 `return answer`。诊断块可以出现在进度流里。最终回答只来自本次运行中最后一条含有可见文本的消息。

## 原版 DSH 在哪里做这件事

- [`extractTextContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/message.ts#L344-L348) 只选择文本块，默认按原顺序无分隔拼接，保留块中已有的空白。
- [`outcome.text`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L97-L103) 只有拼接结果非空才更新答案，后续不含正文的请求不会清除已有结果。
- [`thinking`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L272-L278) 机器进度逐块区分思考和正文，不需要依赖最终答案倒推消息有哪些块。

## 进阶实作　把逐块输出与最终正文分开

```sh
go run ./cmd/learn -deep 383
go test -overlay=./_deep383/overlay.json -v ./internal/headless -run '^TestDeep383'
```

在 `_deep383/projection.go` 重建 [`assistant`](../go/internal/headless/projection.go)，用[进阶测试](../go/internal/headless/deep383_test.go)检查。

先把更新条件临时去掉，观察最后一条工具消息如何清空正文。修复后检查终端答案为“余七件”，同时机器流中两个文本块依旧各占一行。

对照 [TypeScript 的 `joined`](../ts/headless-output.ts) 和 Go 的 `assistant`，混合文本、诊断片段和工具块，再追加没有正文的一条消息。

[382 工具参数解析失败时原样保留什么](382-callinput.md) ← [全书目录](README.md) → [384 重试了两次怎样避免把累计用量算重](384-retrytotal.md)
