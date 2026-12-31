# 306 为什么一个表情会把插件链接切错

上章给会话选好了工具。现在店员问“这个库存插件为什么没启用”，还从编辑器里插入了一条插件链接。第一步很小，先让 Go 准确地告诉编辑器，这条链接从哪里开始，到哪里结束。后面才能谈查资料和改配置。

把 `🥝 @[果](dsh-plugin:box)` 复制到草稿里。`果` 是店员看见的文字，`box` 是宿主要查的包名。整个标记应该能一次选中，连同最后一个右括号。试着分别用 `len(prefix)` 和 `len([]rune(prefix))` 猜起点，答案是 5 和 2。浏览器需要的却是 3。

在 `go` 目录运行

```sh
go run ./cmd/learn 306
go test -v ./_work -run '^Test306'
```

在 `_work/306_pluginmention.go` 补全 `MentionSpan`。先读[用例](../go/learn/306_pluginmention_test.go)，再对照[参考实现](../go/learn/306_pluginmention.go)。

## 先选对计数单位

1. 把前缀视作两个字符。Go 字符串里的表情占四个 UTF-8 字节，空格占一个。Go 的正则匹配位置也用字节表示。
2. 浏览器字符串按 UTF-16 单元编号。这个表情占两个单元，空格占一个。用 `utf16.Encode` 编码前缀，再取长度。
3. 同样计算整个标记的宽度。输出 `[3, 23)`，意思是第 3 个位置算在内，第 23 个位置留给后面的字符。把表情移到标签里重算，就知道为何宽度也要转换。

## 进阶实作　让 Go 返回浏览器可用的链接区间

```sh
go run ./cmd/learn -deep 306
go test -overlay=./_deep306/overlay.json -v ./internal/plugin -run '^TestDeep306'
```

在 `_deep306/reference.go` 重建 [`NextPluginMention`](../go/internal/plugin/reference.go)，用[进阶测试](../go/internal/plugin/deep306_test.go)检查。

进阶版本接收的是整段正文。先用 `byteOffset` 把调用者给的起点换成 Go 可以切片的字节位置，再从这里扫描。匹配出合法包名后，还原标签里的转义，最后把两端都换回前端单位。切片用原来的文本，不能先移除反斜杠，否则下一条的下标会提前。

## 沿原版 DSH 来回走一次

从 [`MENTION_SOURCE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/grammar.ts#L8-L11) 看链接的形状，跟到 [`formatPluginMention`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/grammar.ts#L58-L62) 看标签里的右方括号为何要加反斜杠。再读 [`nextPluginMention`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/grammar.ts#L71-L80)。它从 `lastIndex` 继续查找，跳过大写包名 `Bad`，直接返回 JavaScript 字符串上的位置。[课程 TS](../ts/plugin-reference.ts)使用同一计数方式。

用[共享样例](../tests/fixtures/plugin.json)的 `mention` 再算一次。第一个标签读成“货]架”，从上一次终点继续，下一条合法记录的包名是 `fruit`。此时只识别了引用，还没有加载任何插件。

[305 重启后该恢复哪一次选择](305-presetresume.md) ← [全书目录](README.md) → [307 同一个插件有两个名字该保留哪一个](307-pluginrefs.md)
