# 387 每个字段都不长为何整条记录还会超限

一组工具参数中每个字符串都没超过上限，拼成一行仍能超过 32 KiB。按字节硬切最后的括号，后面的消费者就无法继续解析。

在 `go` 目录运行

```sh
go run ./cmd/learn 387
go test -v ./_work -run '^Test387'
```

在 `_work/387_linebudget.go` 补全 `LineBudget`。先读[用例](../go/learn/387_linebudget_test.go)，再对照[参考实现](../go/learn/387_linebudget.go)。

## 动手跟一次状态变化

1. **为行尾留位置**。找到 `if len(full)+1`。限制作用在整个传输帧上。刚好能装下 JSON 而放不下最后一个换行也要降级。
2. **去掉嵌套输入**。找到 `if len(scalars)+1`。只留顶层的数字和字符串等标量后重新编码，再判断这一行是否放得下。
3. **留下最小事件**。找到 `if len(kind)+1`。即使字段都很短，字段数量仍可能过多。最后只显示类型，运行时代码还会加截断标记。

## 原版 DSH 在哪里做这件事

- [`boundJsonLine`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L132-L140) 字符串限制结束后重新编码整行，并为输出行结束符预留一个字节。
- [`scalars`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L141-L147) 删除数组、对象等容器，保留顶层标量和截断标记，然后再次编码计量。
- [`bounded.type`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L146-L149) 只保留事件类别和截断标记作为最终回退，避免产出半截 JSON。

## 进阶实作　为超长事件保留可解析的最小行

```sh
go run ./cmd/learn -deep 387
go test -overlay=./_deep387/overlay.json -v ./internal/headless -run '^TestDeep387'
```

在 `_deep387/bound.go` 重建 [`BoundLine`](../go/internal/headless/bound.go)，用[进阶测试](../go/internal/headless/deep387_test.go)检查。

进阶测试精确生成一行 32768 字节的数据，再多加一个字符。第一行必须完整，第二行会去掉嵌套输入。如果顶层标量也装不下，保留类型与截断标记。最后一行答案走另一条路径。

对照 [TypeScript 的 `boundLine`](../ts/headless-output.ts) 和 Go 的 `BoundLine`，把行尾算进去，检查多一个字节后保留哪几项。

[386 嵌套的工具输入怎样限制大小和深度](386-boundtree.md) ← [全书目录](README.md) → [388 终端已经有答案为什么命令仍会失败](388-runexit.md)
