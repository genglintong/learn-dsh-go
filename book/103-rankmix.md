# 103 先回来的网页，可以占满所有引用吗

现在有两条确定合法的查询。铅笔给出 A、B，尺子给出 C、D。网络的返回顺序刚好相反，尺子先到。模型只能接收三条来源。你希望它看到 C、D、A，还是 A、B、C？

两种拼接都会让某个查询的第二名排到另一个查询的第一名之前。原版采用的顺序是 **A、C、B**。这一章把“谁先回来”和“谁排在前面”拆开实现。

## 第一步　画出结果槽

| 时刻 | 槽 0，铅笔 | 槽 1，尺子 | 是否可以合并 |
| --- | --- | --- | --- |
| 发出两次请求 | 等待 | 等待 | 否 |
| 尺子先到 | 等待 | C、D | 否 |
| 铅笔后到 | A、B | C、D | 是 |

在 `go` 目录运行

```sh
go run ./cmd/learn 103
go test -v ./_work -run '^Test103'
```

在 `_work/103_rankmix.go` 补全 `InterleaveLinks`。先读[用例](../go/learn/103_rankmix_test.go)，再对照[参考实现](../go/learn/103_rankmix.go)。

先把两组切片按行读一遍，再按列读。想让第一名先出现，就让外层循环走名次，内层循环走查询。每一组长度不同，取 `group[rank]` 以前都要先判断越界。第一组、第二组若都没有结果，循环应当一次也不进。

第二次运行把 D 换成 A。仍只展示 A、C、B。但现在没有遗漏第四个新链接。把去重放在容量判断之前，遇到已经显示过的 URL 允许继续。只有再看到一个不同的 URL 时，才设置 `truncated`。

## 第二步　把并发加回来

[Go 的 searchAll](../go/internal/web/search.go) 为每个查询带上 `index`，把完成消息交给同一个接收者。只有接收者写结果槽，结果无需在多个 goroutine 之间抢锁。第一个失败到达时取消同批请求，继续取完剩下的完成消息，最后返回原始故障。一个因为兄弟失败才被取消的请求，不能抢走最初的报错。

[TS 的 search](../ts/web-search.ts) 借助 `Promise.all` 保留输入顺序。失败后会中止其他任务，再等它们全部结算。打开阅读器，先选择“第二组先返回”，然后换成“第一组先返回”。中间两个槽位的变化顺序会交换，最后一行应当相同。

## 原版 DSH 有两次去重

从 [`mapAnthropicResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-search-deepseek/src/provider.ts#L159-L188) 找到单次服务响应内的 URL 集合，再看 [`capSources`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web/src/index.ts#L332-L335) 如何截去每组超量数据。[`runSearchQueries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L267-L293) 用输入的下标填槽，[`mergeSearchResults`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L297-L331) 使用新的集合做跨查询去重。某组在进入合并器之前已经截断，合并器没有能力找回那一页，要把这个事实传下去。

## 进阶实作　按名次交错并保留第一份证据

```sh
go run ./cmd/learn -deep 103
go test -overlay=./_deep103/overlay.json -v ./internal/web -run '^TestDeep103'
```

在 `_deep103/search.go` 重建 [`mergeResults`](../go/internal/web/search.go)，用[进阶测试](../go/internal/web/deep103_test.go)检查。

给两条相同 URL 写上不同标题。结果保留排在前面的那个标题。然后把第二组的 `Truncated` 改成 `true`，即使最终没有超过三条，结果仍须提示不完整。

[102 模型给了六个词，究竟要发几条查询](102-queries.md) ← [全书目录](README.md) → [104 模型看到的摘要，为什么和界面不同](104-webquote.md)
