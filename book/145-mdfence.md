# 145 一段工具输出如何截断后面的回答

## 让工具打印一段 Markdown

第 144 章把中间步骤放进了折叠框。假如工具本身是读取教材，它就很可能返回一行包含三个反引号的示例。外面也用三个反引号包起来，读者会看到代码块在一半处结束。接下来的一行 `</details>` 甚至能关掉工具所在的折叠框。

在 `go` 目录运行

```sh
go run ./cmd/learn 145
go test -v ./_work -run '^Test145'
```

在 `_work/145_mdfence.go` 补全 `ResultFence`。先读[用例](../go/learn/145_mdfence_test.go)，再对照[参考实现](../go/learn/145_mdfence.go)。

## 用一个计数器复现

从 `size = 3` 和 `run = 0` 开始。把三个连续反引号交给 `ResultFence`，每读一个字符记下两个变量。

| 已读字符数 | 当前连续长度 | 外层需要的长度 |
| --- | --- | --- |
| 1 | 1 | 3 |
| 2 | 2 | 3 |
| 3 | 3 | 4 |

在第二个字符后插入换行再跑。第三个反引号重新从 1 开始数，外层仍可用 3。若只统计总数，两种输入无法区分。原版 DSH 的 [`fenced`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L268-L274) 同样先找最长的连续串，包好工具结果之后，里面的文字当普通数据看待。

## 助手原本就在写 Markdown

整段用围栏包起来，标题、列表也会变成代码。改为逐行扫描。普通行中认出 [`openingFence`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L334-L342) 就记下标记类型和长度。读到同类且不短于它的结束行才退出。直到末尾仍在代码里，就用 [`closeUnfinishedFence`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L350-L355) 补上结束行。只在折叠框的普通文字里，[`escapeWrapperTagsOutsideFences`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L359-L367) 才需要处理意外出现的包装标签。

## 进阶实作　闭合代码块并保护折叠边界

```sh
go run ./cmd/learn -deep 145
go test -overlay=./_deep145/overlay.json -v ./internal/sessionexport -run '^TestDeep145'
```

在 `_deep145/markdown.go` 重建 [`protect`](../go/internal/sessionexport/markdown.go)，用[进阶测试](../go/internal/sessionexport/deep145_test.go)检查。

用制表符开头的 `<summary>` 是缩进代码。给制表符前加一个空格，原版的缩进判断将它视为普通文字。这正是两端早期写错的例子。先去掉空格再检查首字符，两种输入就被合并了。改为用原行判断缩进。对照 [TS 的 protect](../ts/export-markdown.ts) 和[共用样本](../tests/session-export.mjs)，确认第二种标签显示为文字，代码区里的标签保持原样。这些规则只负责排版，不能替代网页渲染时对不可信 HTML 的安全处理。

[144 先返回的结果为什么排在后面](144-toolpairs.md) ← [全书目录](README.md) → [146 工具参数为什么不能直接缩进](146-argorder.md)
