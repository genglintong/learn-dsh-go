# 104 模型看到的摘要，为什么和界面不同

我们拿到三条网址了。第一条里有一句原始摘录“价签写着 7 元”，还有搜索服务生成的一段较长摘要。下一步模型需要一小段有用的信息，读者在界面上却想核对原始摘录。如果改写同一份字段，其中一边就再也拿不到想要的数据。

## 第一步　保留两张视图

在 `go` 目录运行

```sh
go run ./cmd/learn 104
go test -v ./_work -run '^Test104'
```

在 `_work/104_webquote.go` 补全 `QuoteSource`。先读[用例](../go/learn/104_webquote_test.go)，再对照[参考实现](../go/learn/104_webquote.go)。

`QuoteSource` 返回两个值。第一个是送进下一次模型请求的短文本，第二个始终是原始摘录。先写第二个值的测试，再开始缩短第一个值。这样每次改预算都能看见有没有意外改坏展示数据。

把输入摘要设为“价格🌕优惠”，两侧加上空格。`strings.Fields` 加 `Join` 将连续空白折成一个空格。得到的正文正好 6 个 UTF-16 单位。

| 上限 | 模型读到 | 为什么 |
| --- | --- | --- |
| 6 | 价格🌕优惠 | 正好容纳，不加省略号 |
| 5 | 价格🌕… | 给省略号留一格，正文还能放 4 格 |
| 4 | 价格… | 正文只剩 3 格，不能拆圆月 |
| 1 | … | 只放得下说明 |

把摘要换成几个空格。模型应退回到原始摘录。这项上限只用于摘要，原始摘录并不会因此变成一个省略号。复用第 100 章实现的 `WebPrefix`，先判断是否真的超限，再用扣掉一格的预算截一次。

## 第二步　追踪原始摘录从哪里来

[Go 的 mapNative](../go/internal/web/provider.go) 先收集文本块里的引文，按 URL 记住第一条有用的原话。然后遍历来源。若来源已经有摘录，用它自己的。若没有，再按 URL 取引文。这样引文即使在来源后面出现，也能补得上。专用搜索接口走 `mapAPI`，还会检查标题、摘录与日期的类型。

读 [Go 的 renderSearch](../go/internal/web/search.go)。它把可点击的链接、选中的文本和日期放入模型结果。`Source.Summary` 的 JSON 标签让序列化跳过摘要，避免重复保存。对照 [TS 的 format](../ts/web-search.ts)，它在构造元数据时单独剔除了摘要字段。

## 原版 DSH 的输出路径

[`citationSnippets`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-search-deepseek/src/provider.ts#L131-L147) 收集引文，[`modelSource`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L172-L179) 折叠和缩短摘要。之后有两条路径。[`formatSearchOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L87-L109) 给模型拼接可引用的 URL 和外部资料提醒，[`searchMetaFromValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L188-L195) 只投影展示需要的字段。工具调用完成时两者一起产生。重开会话时应该能接着读旧结果，不应为了重新显示一次引用又访问商店。

## 进阶实作　分开模型摘要和显示摘录

```sh
go run ./cmd/learn -deep 104
go test -overlay=./_deep104/overlay.json -v ./internal/web -run '^TestDeep104'
```

在 `_deep104/search.go` 重建 [`excerpt`](../go/internal/web/search.go)，用[进阶测试](../go/internal/web/deep104_test.go)检查。

分别断言模型文本含有缩短的摘要，以及序列化后的元数据只含原摘录。单独看最后回答的“7 元”不足以发现混用了两层数据。

[103 先回来的网页，可以占满所有引用吗](103-rankmix.md) ← [全书目录](README.md) → [105 上一秒发满了，谁能拿到下个名额](105-webslot.md)
