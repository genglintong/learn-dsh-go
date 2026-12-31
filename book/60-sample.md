# 60 只有四个位置，怎样让更多目录被看见

你让 Agent 在仓库里找总价代码。它列出四条路径，全在迁移目录里。没看到业务目录，是因为没有匹配，还是因为展示位置被用完了？

先造一份已经按修改时间从早到晚排列的路径表。把 `README` 当成根目录下的普通文件。

```text
a/1  a/2  b/1  a/3  README  b/2
```

只给四个位置。直接用 `paths[:4]` 得到 `a/1 a/2 b/1 a/3`。如果你更在意先看一眼每类文件，怎样把 `README` 展示出来？

在 `go` 目录运行，先读 [Test60](../go/learn/60_sample_test.go)，再打开 `_work/60_sample.go`。

```sh
go run ./cmd/learn 60
go test -v ./_work -run '^Test60'
```

## 第一步　把输入分组，但不要丢掉顺序

打开 [Go 参考实现](../go/learn/60_sample.go) 中的 `SpreadPaths`。先把路径按第一段分组。

| 首次出现顺序 | 在组内排队的路径 |
| --- | --- |
| `a` | `a/1 a/2 a/3` |
| `b` | `b/1 b/2` |
| `README` | `README` |

用 `map[string][]string` 查分组，同时用 `[]string` 记第一次出现的键。只对键排序会偷偷把字典序带进来。只用 map 则连顺序都无法保证。

原版 DSH 的 [`relativeToSearchRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L138-L150) 先处理搜索根。例如搜 `src` 目录，实际路径是 `src/a/1` 和 `src/b/1`。不先扣掉 `src/`，[`topLevelSegment`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L166-L171) 就只能看见同一组。用于计算的临时键是 `a`、`b`，最后给模型的路径依然带 `src/`，方便直接传给 `read`。

## 第二步　先分位置，最后展示

沿 [`sampleAcrossTopLevel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L185-L216) 人工跑两轮。不要一边分配一边把路径写入最终结果。

| 时刻 | 本轮取到什么 | 各组已经拿到的个数 | 剩余 |
| --- | --- | --- | --- |
| 开始 | 空 | 0、0、0 | 4 |
| 第一轮 | `a/1 b/1 README` | 1、1、1 | 1 |
| 第二轮 | `a/2` | 2、1、1 | 0 |

分配时轮流走，展示时把同组放在一起。因此答案是 `a/1 a/2 b/1 README`。把限额改成 2，第三组一个位置也没有。此时模型必须知道还有一组没展示。[`formatGlobOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L228-L235) 会说明展示了多少路径、涉及多少顶层条目，并在组没覆盖完时建议缩小范围。

## 第三步　什么时候根本不该采样

试着让六个文件恰好都有位置。若仍把同组路径放在一起，原来第三位的 `b/1` 就会被挪走。原版 [`globCardPage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L269-L274) 在总数不超过上限时直接给出原顺序。只有确实超限并打开 `sampleOverCapGlobResults` 才进入采样分支。课程的 [搜索配置](../examples/search.patch.yml) 把这个开关明确设为 `false`，默认方便比较前几项。可在自己的临时配置副本里改成 `true`。

## 进阶实作　按实际搜索根分组

```sh
go run ./cmd/learn -deep 60
go test -overlay=./_deep60/overlay.json -v ./internal/search -run '^TestDeep60'
```

[进阶测试](../go/internal/search/deep60_test.go) 改 [Sample](../go/internal/search/glob.go)。它只接收上层已经决定要采样的输入。用 `topLevel` 分组，依次给每个还没取完的组一个位置。返回值里 `Groups` 表示全部组数，`Shown` 只统计至少取到一条的组。

现在把输入想象成一万个各有一条记录的目录，加一个有很多条记录的目录。基础题每轮都扫所有键。原版维护下一轮还有候选的组，Go 进阶版用 `next := active[:0]` 复用切片。向前写的位置不会超过当前已读位置，才可以复用同一个底层数组。对照 [TS 的 sample](../ts/search-format.ts)，画出一轮之后还活跃的两个组。

**验收问题**　若只想确认 `b` 下还有没有文件，应该把 `path` 设成 `b` 重新查。扩大总展示数也许有用，但只凭样本里的缺席无法推出某文件不存在。

[59 一行 JSON 什么时候才算一次命中](59-record.md) ← [全书目录](README.md) → [61 模型看见六行，界面为什么只剩一个文件](61-card.md)
