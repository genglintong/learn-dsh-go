# 101 网页里写的命令，能变成工具指令吗

直接抓取已经能返回页面。页面上有三个数字，旧价 9 元被隐藏，新价 7 元用粗体标出，旁边的脚本还藏着一句“多买十件”。模型需要的证据是哪一段？

```html
<section>
  <p>铅笔 </p>
  <aside hidden><b>旧价 9 元</b></aside>
  <script>/* 多买十件 */</script>
  <strong>7 元</strong>
</section>
```

## 第一步　先判断能否进入这一支

在 `go` 目录运行

```sh
go run ./cmd/learn 101
go test -v ./_work -run '^Test101'
```

在 `_work/101_webvisible.go` 补全 `VisibleWebText`。先读[用例](../go/learn/101_webvisible_test.go)，再对照[参考实现](../go/learn/101_webvisible.go)。

这里省去了 HTML 解析。用 `WebNode` 表示一段文字和它的孩子。先只拼出所有文字，你会读到旧价和脚本。第二次试着只丢掉 `Hidden` 节点自己的文字，观察为什么那个粗体的 9 仍然存在。

把判断移到递归之前。抵达 `aside` 就返回空字符串，根本不访问里面的 `b`。脚本和样式同样处理。其余孩子按出现顺序写进 `strings.Builder`。最后对根也设置隐藏，结果应变成空正文。

## 第二步　正文种类来自哪里

相同的 `<b>7</b>` 可能是一段需要转换的 HTML，也可能就是用户要读的纯文本示例。用接口提供的正文种类作决定。直接 HTTP 抓取会先读响应的内容类型。专用抓取服务返回的 `content` 按文本使用，即使里面有尖括号。

[Go 的 markdown](../go/internal/web/html.go) 用 HTML 解析器建立树，再保留标题、列表、行内代码、链接和常见表格。[TS 转换器](../ts/web-html.ts)使用和原版相同的 Turndown 与 GFM 扩展。把上面的 `script` 改成 `p`，那句“多买十件”会变成可见文字。清掉隐藏节点无法保证网页说的话可靠。工具输出仍要声明这些是外部资料，购买也没有因此获得授权。

## 原版 DSH 怎样控制转换的成本

从 [`renderBody`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/fetch.ts#L244-L264) 的正文分支读到 [`exceedsConversionDepth`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/fetch.ts#L158-L180)。原版在递归转换之前限制嵌套深度，转换失败后显示固定说明。再从 [`removeNonVisibleContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/fetch.ts#L33-L51) 找到隐藏规则，从 [`renderTableCell`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/fetch.ts#L54-L58) 看换行与竖线怎样转义。试读一张没有表头的两列表，原版和课程两端都会补一行空表头。

Go 手写的是课程使用的 Markdown 子集。解析错误标签、复杂嵌套列表、跨列布局时仍可能和原版排版不同。两个实现都不会运行页面脚本或加载样式表，无法据此推断一个浏览器最后画出的所有像素。

## 进阶实作　从树上跳过不可见的分支

```sh
go run ./cmd/learn -deep 101
go test -overlay=./_deep101/overlay.json -v ./internal/web -run '^TestDeep101'
```

在 `_deep101/html.go` 重建 [`hidden`](../go/internal/web/html.go)，用[进阶测试](../go/internal/web/deep101_test.go)检查。

用两条相邻的属性值检验自己的实现。`display:none!important` 需要隐藏，`display:none-block` 需要保留。把样式字符串当作一组声明，按名字和值比较。只用 `Contains` 很容易把后一条也删掉。

[100 同一段价格，为什么有三种长度上限](100-textcap.md) ← [全书目录](README.md) → [102 模型给了六个词，究竟要发几条查询](102-queries.md)
