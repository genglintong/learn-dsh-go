# 385 截断一条中文进度时边界该落在哪

“货架”用 UTF-8 编码后占六字节。给进度行里的这个字符串五字节预算，直接切片会留下第二个汉字的两个残缺字节。

在 `go` 目录运行

```sh
go run ./cmd/learn 385
go test -v ./_work -run '^Test385'
```

在 `_work/385_utf8budget.go` 补全 `TrimPreview`。先读[用例](../go/learn/385_utf8budget_test.go)，再对照[参考实现](../go/learn/385_utf8budget.go)。

## 动手跟一次状态变化

1. **计量输入的实际字节**。找到 `if limit >= len(text)`。这里一个汉字占三个 UTF-8 字节。进度块按编码字节限制，最终答案另有一条输出路径。
2. **检查切点是否为字符边界**。找到 `utf8.RuneStart`。如果切点落在后续字节，就向前移动到这个字符的起始位置。输出前缀不能带半个汉字。
3. **告诉外层是否发生裁剪**。找到 `return text[:limit], true`。原文完整时保留原样。任何一个字符串被裁剪，外层事件就必须标上截断标记。

## 原版 DSH 在哪里做这件事

- [`MAX_STRING_BYTES`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L15-L22) 单个字符串、整行和行末分隔分别计量，长度单位是编码后的字节。
- [`truncateUtf8`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L52-L56) 先取字节前缀再解码并去除末尾损坏的字符，不能按可见字符数估算。
- [`boundValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L69-L74) 字符串没有超过预算时保持原值，真正裁剪时才向外传播截断标记。

## 进阶实作　在 UTF-8 边界结束预览

```sh
go run ./cmd/learn -deep 385
go test -overlay=./_deep385/overlay.json -v ./internal/headless -run '^TestDeep385'
```

在 `_deep385/bound.go` 重建 [`cut`](../go/internal/headless/bound.go)，用[进阶测试](../go/internal/headless/deep385_test.go)检查。

把上限依次改为 2、3、5、6，预览分别为空、货、货、货架。小练习缩小了上限。真实进度每个字符串最多 8192 字节，12000 个“货”的用例仍要在最终答案里完整出现。

对照 [TypeScript 的 `clip`](../ts/headless-output.ts) 和 Go 的 `cut`，把两个汉字放到五字节的预算里，比较安全前缀和原文。

[384 重试了两次怎样避免把累计用量算重](384-retrytotal.md) ← [全书目录](README.md) → [386 嵌套的工具输入怎样限制大小和深度](386-boundtree.md)
