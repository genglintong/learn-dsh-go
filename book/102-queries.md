# 102 模型给了六个词，究竟要发几条查询

原来的链接只能证明这家店的价格。用户又想知道别家价格。模型一次给了三个词，依次为“铅笔”“尺子”“铅笔”。你会发出几条网络请求？先问一句，配置允许这一批里最多放几个词？

## 第一步　把上限设成 2

在 `go` 目录运行

```sh
go run ./cmd/learn 102
go test -v ./_work -run '^Test102'
```

在 `_work/102_queries.go` 补全 `PrepareQueries`。先读[用例](../go/learn/102_queries_test.go)，再对照[参考实现](../go/learn/102_queries.go)。

三个词只有两个不同值。假如先去重，去重后的切片正好有两项，看起来能发。现在换成同一个词重复一万次。调用者已经提交了一个超过约定大小的数组，不能因为碰巧重复就绕过输入限制。

把数量检查移到最前面。上限为 2 时整个请求失败。改成 3 后，应按输入次序得到“铅笔”“尺子”。再把最后一个词改成只含空格。如果第一轮判断已经发出了请求，现在无法撤回前两个查询。正确做法是先产生完整的计划，让调用者只在成功时执行。

| 路径 | 输入 | 结果 |
| --- | --- | --- |
| 形状检查 | 数组中含数字 | 返回参数所在下标 |
| 业务检查 | 空数组或纯空白词 | 一条都不发 |
| 去重 | `A`、` A `、`A` | 保留头两个不同的原文 |

## 第二步　一个词和一个问题的区别

[Go 的 parseQueries](../go/internal/web/search.go) 在模型参数类型检查后工作。保留原文的切片交给 `searchAll`，独立的集合只回答“以前见过吗”。[TS 的 invalidQuery 与 search](../ts/web-search.ts) 先检查，然后利用 `Set` 的插入顺序。

原版还支持另一条输入。用户问“请看这个项目的报价，有没有更便宜的铅笔”，模型可能只发出“铅笔 价格”。把原始问题一并交给搜索提供方会多披露信息。这也是课程默认只发送查询词的原因。宿主必须明确设置 `DSH_WEB_SEND_QUESTION=1`，同时启用 `sendOriginalQuestion`，才会把当次用户问题的有限片段交给专用搜索接口。练习无需打开这个开关。

## 原版 DSH 的四个入口

先看 [`applyWebSearchTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L349-L367) 声明什么叫数组，再找 [`parseSearchArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L53-L65) 中数量、非空和去重的先后关系。[`runSearchQueries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L267-L293) 接住已经合法的整批词，按查询而非按工具调用编号分配结果。最后看专用搜索服务的 [`boundedQuestion`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-deepseek-api/src/search.ts#L158-L162)，它折叠空白，并按码点取前 128 个。不要把第 100 章的 UTF-16 预算直接套用在此处。

## 进阶实作　整批验证后再发第一条

```sh
go run ./cmd/learn -deep 102
go test -overlay=./_deep102/overlay.json -v ./internal/web -run '^TestDeep102'
```

在 `_deep102/search.go` 重建 [`parseQueries`](../go/internal/web/search.go)，用[进阶测试](../go/internal/web/deep102_test.go)检查。

把第二个查询改成非法类型。正常工具会在结构检查就拦住它。进阶测试还会直接调用解析器，让这层单独面对错误。返回错误时不应附带先前已经通过的那部分查询。

[101 网页里写的命令，能变成工具指令吗](101-webvisible.md) ← [全书目录](README.md) → [103 先回来的网页，可以占满所有引用吗](103-rankmix.md)
