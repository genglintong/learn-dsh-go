# 65 字节、字符和估算 token 到底在数什么

把 `ABCD` 换成 `X中😀`。磁盘上的内容从 4 字节变成了 8 字节，Go 的 `range` 从走 4 次变成了 3 次。这两个文本块在 DSH 的这套估算里却一样贵。假如你拿 `len(s)` 决定该不该保存长结果，这一行就可能被误判。

## 先把同一份输入手算三遍

在 `go` 目录运行，先读 [Test65](../go/learn/65_units_test.go)，再打开 `_work/65_units.go`。

```sh
go run ./cmd/learn 65
go test -v ./_work -run '^Test65'
```

给 `MeasureText` 的第一个参数传 `"X中😀"`。画三列，每读一个字符就更新累计值。

| 刚读完 | Go 的 UTF-8 字节数 | UTF-16 编码单元数 | 已读 Unicode 码点数 |
| --- | ---: | ---: | ---: |
| X | 1 | 1 | 1 |
| 中 | 4 | 2 | 2 |
| 😀 | 8 | 4 | 3 |
| !（再加一个字符试试） | 9 | 5 | 4 |

第 63 章的文件按第一列写入。原版 DSH 的 JavaScript 字符串 `length` 取第二列。Go 迭代的 `rune` 对应第三列。一个可见的表情还可能由多个码点组成，本章只保证码点完整。

1. 用 `len(text)` 记字节数。先犯一次错，直接把它当成 `Units`。第一行英文测试能过，混排那组会报 `8` 对 `4`。
2. 用 `for _, r := range text` 依次读码点，把 `utf16.RuneLen(r)` 相加。对合法字符串，英文和这个汉字各占 1，😀 占 2。
3. 每个文本块先付 4，再按每 4 个单元一组向上取整。写成 `4 + (units+3)/4`。空块仍要 4，`X中😀` 要 5，加上感叹号变成 6。
4. 最后看 `A` 和 `B`。分成两块要 5+5，拼成一块只要 5。提早合并会影响后续是否超限。

对照[Go 参考实现](../go/learn/65_units.go)和运行时 [Price](../go/internal/spill/retain.go)。这里只估算工具内容块，模型厂商实际分词和整个请求的消耗另计。

## 原版 DSH 的单位从哪里来

先读 [`CHARS_PER_TOKEN`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/estimate.ts#L11-L19)，顺着 [`estimateContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/estimate.ts#L42-L59) 找出逐块相加的位置。再读 [`pricing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/index.ts#L58-L76)，图片由当前路由的图片计价和随图文字决定。拿 PNG 文件大小代入文本公式会得出无意义的预算。[Go 的 priceResult](../go/cmd/dsh/sdk_spill.go) 在能确定图片路径和计价方式时才交给通用策略；另看 [TypeScript 的计量与切片](../ts/spill-policy.ts)。

## 进阶实作　完整保留首尾字符

```sh
go run ./cmd/learn -deep 65
go test -overlay=./_deep65/overlay.json -v ./internal/spill -run '^TestDeep65'
```

[进阶测试](../go/internal/spill/deep65_test.go)

预算为 5，扣除块开销后还有 4 个 UTF-16 单元。试着从 `abc😀xyz` 头部取。读完 `abc` 还剩 1，表情要 2，于是收手。反方向从末尾取应得到 `xyz`。跳过表情再补一个字母会破坏连续性。

原版 [`fitText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/retention.ts#L27-L37) 用二分试出可用长度，由 [`textSlice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-policy/src/retention.ts#L16-L24) 修正切在代理对中间的位置。Go 已经知道文本公式，可以反推单元上限。每次用 `utf8.DecodeRuneInString` 或 `DecodeLastRuneInString` 同时得到码点和实际字节宽度。能整段放下才移动字节边界，最后切字符串一次。

验证方法也值得单独学。进阶测试枚举每一个合法切点，再用 `Price` 选出最长且装得下的前缀或后缀。让实现追求效率，让测试追求容易核对。只断言 UTF-8 有效，永远返回空串也能混过去。下一章让这两个方向在同一段文本上相遇。

[64 过期结果怎么清，才不会误删旁边的文件](64-expire.md) ← [全书目录](README.md) → [66 只给十个 token，怎么同时看清开头和结尾](66-ends.md)
