# 61 模型看见六行，界面为什么只剩一个文件

同一条工具调用，模型说“命中六行”，界面上却只展开一个文件。假设三个 Go 文件各命中两行。你会先去查搜索程序、模型，还是渲染界面？

打开 [SDK 实验](../tests/sdk-search.mjs)，搜索 `groups metadata by file`。它特意把 `searchMetaMaxBytes` 设为 1。测试同时要求正文含三个文件、卡片只有一组、这组仍含完整两行，且 `total=6`。这四个断言可以同时成立。

在 `go` 目录运行，先读 [Test61](../go/learn/61_card_test.go)，再打开 `_work/61_card.go`。

```sh
go run ./cmd/learn 61
go test -v ./_work -run '^Test61'
```

## 第一步　沿两条出口分别看

```text
rg 的全部匹配 6 行
  └─ 按匹配条数和行长得到预览
       ├─ tool_result 正文 → 下一份模型请求
       └─ 结构化 meta → SDK 事件 → 客户端卡片
```

原版 DSH 的 [`grepSearchMeta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L130-L138) 从已经保留的匹配出发。[`groupMatchesByFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L80-L89) 把同一份文件的多行合为一组。卡片预算只作用在下面这条支路。路径查询则使用 [`globSearchMeta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L157-L165)，每一项是一整条路径。两条出口共用命中总数，展示长度可以不同。

## 第二步　算一次字节账

为方便手算，先用只有路径的卡片。[Go 参考实现](../go/learn/61_card.go) 的 `PathCard.Size` 计算紧凑 JSON 的 UTF-8 字节数。不要按文件名字符数相加。键名、引号、逗号、布尔值以及数字都占空间。

```json
{"shape":"paths","paths":["货.go","b.go","c.go"],"truncated":false,"total":3}
```

上面这份对象正好 78 字节，不算示例最后的换行。按原版 [`metaBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L92-L94) 和 [`capMetaBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/presentation.ts#L107-L117) 的顺序，先量一次整张卡片。只有装不下才把 `truncated` 置为真，再从末尾删完整项，保留至少一项。

| 上限 | 实际字节 | 保留条数 | `truncated` | 原因 |
| --- | --- | --- | --- | --- |
| 78 | 78 | 3 | false | 完整装下 |
| 77 | 77 | 3 | true | `false` 变成 `true` 刚好少一个字节 |
| 76 | 70 | 2 | true | 还差一个字节，整条移除 `c.go` |
| 1 | 63 | 1 | true | 第一项仍然有用，允许超过软上限 |

最容易写错的是第二行。如果你先删一个文件再置位，会少留一项。另一个陷阱是 `total=8`、正文只显示 3 条、卡片预算 999。正文已经截断，卡片放得下也不能把标记抹掉。

## 第三步　换成真实的 Go SDK

进阶代码还遇到过一个跨语言差异。JavaScript 的 `JSON.stringify` 会用三个 UTF-8 字节表示 U+2028，Go 的 `encoding/json` 即使关闭 HTML 转义，也会把这个字符写成六个字节的转义序列。两个特殊分隔符就能多算六个字节，误删最后一条路径。

看 [jsonSize](../go/internal/search/render.go) 怎样逐个识别 JSON 转义。路径里真的含一个反斜杠再接 `u2028` 是另一种输入。这个反斜杠已经被编码成两个反斜杠，计数时要把它们当成一对跳过。用全局字符串替换会误减。对照 [TS 的 card](../ts/search-format.ts)，再看三端测试里含分隔符的文件名。

## 进阶实作　完整保留第一组

```sh
go run ./cmd/learn -deep 61
go test -overlay=./_deep61/overlay.json -v ./internal/search -run '^TestDeep61'
```

[进阶测试](../go/internal/search/deep61_test.go) 补的是泛型函数 `metadata[T any]`。同一段代码既接收 `[]string` 也接收 `[]File`。先测完整对象，再测标记已变、数组为空的固定开销。之后累计每个元素的 JSON 字节数，第二项开始还要加逗号。这样不必每删一个元素就重新编码全部剩余内容。

验证时看三个量。第一组中的两行应一起留下，`total` 仍是三行，原始正文切片仍可用于构造模型请求。这里可以超过一字节的软上限。把这一规则套到第 58 章的原始输出上限会带来什么后果？前者控制展示，后者决定整份数据是否足以支撑结论。

[60 只有四个位置，怎样让更多目录被看见](60-sample.md) ← [全书目录](README.md) → [62 已经搜到那行代码，为什么还不能改](62-locate.md)
