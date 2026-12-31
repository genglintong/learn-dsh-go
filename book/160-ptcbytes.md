# 160 输出预算还剩几个字节

## 给一个汉字留几个位置

现在模型可以让程序读完整个文件，再用 `inspect` 打印它。若不给输出设上限，长文件又会把下一次请求挤满。假设只准花 48 个字节，连续打印一串数字 7。你可能猜会得到 48 个 7。让第 163 章的恢复实验先告诉你答案，第一块只有 44 个。

在 `go` 目录运行

```sh
go run ./cmd/learn 160
go test -v ./_work -run '^Test160'
```

在 `_work/160_ptcbytes.go` 补全 `InspectPrefix`。先读[用例](../go/learn/160_ptcbytes_test.go)，再对照[参考实现](../go/learn/160_ptcbytes.go)。

## 从一个能写在纸上的 JSON 数组算起

先只输出一段文字。数组两边各一个方括号，字符串两边各一个双引号，一共用掉四个字节。还没有写入一个字，预算已经从 48 减到 44。如果再加一段文字，还要给逗号和新的引号留位。

把内容换成汉字“价”、数字 7 和一个真实换行。依次增加上限，记下每一步最远能走到哪里。

| 总上限 | 减去外壳后 | 能留下的内容 |
| --- | --- | --- |
| 6 | 2 | 放不下第一个汉字 |
| 7 | 3 | 价 |
| 8 | 4 | 价7 |
| 9 | 5 | 价7，换行转义还差一个字节 |
| 10 | 6 | 价7 和换行 |

写 Go 时可以按 `range` 取完整字符。普通字符看 UTF-8 长度，双引号、反斜线和换行看 JSON 转义长度。试着对字符串直接切字节，六字节这一行会留下半个汉字。遇到第一个放不下的字符就停，不能跳过它去捡后面的数字。

## 原版 DSH 如何处理第二次输出

[`OutputLedger`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/output-ledger.ts#L12-L19) 从空数组开始计费，[`admit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/output-ledger.ts#L20-L37) 一旦截断就拒绝后续条目。对照 [`serializedCharacterBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/output-json.ts#L66-L79) 和 [`truncateJsonStringBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/output-json.ts#L166-L179)，前者计算单个字符实际成本，后者只推进完整前缀。原版还处理孤立的代理项，Go 练习的输入是有效的 UTF-8。

## 进阶实作　只截取装得下的完整字符

```sh
go run ./cmd/learn -deep 160
go test -overlay=./_deep160/overlay.json -v ./internal/ptc -run '^TestDeep160'
```

在 `_deep160/output.go` 重建 [`add`](../go/internal/ptc/output.go)，用[进阶测试](../go/internal/ptc/deep160_test.go)检查。

对照 [TS 的 ProgramOutput](../ts/ptc-output.ts)和 Go 的 `ledger.add`。正式版本要对付多条输出和图片。试把上限保持在 48，把连续的数字改成反复出现的“中文”，只能留下七对。截断提示会单列一块，提醒调用者先读现状，避免重复执行已经完成的动作。

[159 同一份读取结果，为什么有两种样子](159-ptcvalue.md) ← [全书目录](README.md) → [161 让文字和图片留在原来的位置](161-ptcimage.md)
