# 128 怎样留下命中词和两侧的上下文

## 搜到了，但返回的片段里看不见它

用户搜的是绿。文本是「青🍎红绿蓝紫」。如果你把返回值截成前五个字节，连第一个表情都放不完。如果改成五个码点，文本较长时，落在末尾的命中又会被切掉。窗口的起点究竟应该谁来决定？

在 `go` 目录运行

```sh
go run ./cmd/learn 128
go test -v ./_work -run '^Test128'
```

在 `_work/128_hitwindow.go` 补全 `MarkedExcerpt`。先读[用例](../go/learn/128_hitwindow_test.go)，再对照[参考实现](../go/learn/128_hitwindow.go)。

## 先只算第一次命中

1. 在纸上给六个码点编号 0 到 5。绿在 3，窗口预算 5。先向左让出 `5 / 3` 个位置，从 2 开始。
2. 左右都还有内容，两个省略号占去两格，正文只剩三格。拿走红、绿、蓝，得到「…红绿蓝…」。窗口只有两格时，左右各放一个省略号会挤掉命中，改为「…绿」。
3. 把命中换到最后的紫，预算改成 4。窗口能抵达末尾，不再需要右侧省略号。把多余的位置还给正文，结果是「…绿蓝紫」。

练习直接给出命中下标，进入真正的全文索引还要解决两个问题。用户传入的 `OR` 应该被当作查询语法吗？如果原文里有一串换行，按旧位置截取还找得到绿吗？

## 原版 DSH 怎样从命中得到一小段文字

[`quoteFtsData`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/query.ts#L223-L225) 给短语加引号并处理内部引号。SQL 参数化负责把值送给数据库，FTS 还有自己的查询语法，所以这一步仍然必要。命中后数据库在正文里插入一对标记。[`normalizeMarkedText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/query.ts#L296-L316) 去掉标记、折叠空白，同时记下第一次命中在新字符串里的位置。[`makeSnippet`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/query.ts#L269-L294) 随后才会裁剪窗口。

[Go 的 Snippet](../go/internal/sessionquery/search.go) 使用 `[]rune`。[TS 的 snippet](../ts/query-index.ts) 使用码点数组。两边都按码点预算，这与屏幕列宽或一个组合表情所占的总宽度有区别。前面用单个苹果是为了把字节和码点的差异单独展示出来。

## 进阶实作　以首次命中为中心截取摘要

```sh
go run ./cmd/learn -deep 128
go test -overlay=./_deep128/overlay.json -v ./internal/sessionquery -run '^TestDeep128'
```

在 `_deep128/search.go` 重建 [`Snippet`](../go/internal/sessionquery/search.go)，用[进阶测试](../go/internal/sessionquery/deep128_test.go)检查。

在「红」和「绿」之间加两个换行，再把右标记放到「绿」后面。检验输出中只有一个空格，没有高亮控制字符。把预算依次改成 1、2、5 和全文长度。最后到仓库根运行 `node --test --test-name-pattern='session query Go matches literal' tests/contract.mjs`，看引号与 Unicode 片段一起经过数据库。

[127 在线文档为什么不能留在磁盘索引](127-mirrorindex.md) ← [全书目录](README.md) → [129 同一会话命中了五条该展示哪条](129-bestmatch.md)
