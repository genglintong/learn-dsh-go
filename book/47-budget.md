# 47 425 字节的预算怎么发出了 526 字节

先做个估算。全局文件是 180 个 `g`，项目根有一份 `base` 和一份 151 个“甲”。单份读取上限是 500 字节，输出预算是 425 字节。有人在评审时写下 `len(text) <= 425`。等你跑完本章，会知道这条断言为何在原版 DSH 上失败。

## 第一步　先用一行 Go 字符串弄清边界

在 `go` 目录运行，先读 [Test47](../go/learn/47_budget_test.go)，再打开 `_work/47_budget.go`。

```sh
go run ./cmd/learn 47
go test -v ./_work -run '^Test47'
```

小实验把外框缩成 `[正文的字节数]正文`，输入为 `甲a😀乙`。`len` 依次累计到 3、4、8、11。把预算设成 10。能塞进来的最长成品是 `[4]甲a`，占 7 字节。下一个字符需要连续 4 字节。切出前三个字节会产生无效 UTF-8。

1. 先问空正文连同外框能不能放下。`[0]` 至少占 3 字节，预算 2 要返回 `false`，预算 3 能放空正文。
2. 试一个中点 `mid`，把 `end` 初始化成它。如果 `end` 在字符串内部，且 `!utf8.RuneStart(text[end])`，就往回走。原版 [`truncateUtf8`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L84-L95) 检查字节的最高两位。这里保证输入有效，截止点可以等于 `len(text)`，这时不能再索引。
3. 只对 `text[:end]` 成帧，再比较 `len(frame(prefix))`。成功保存前缀，下一次从 `mid+1` 开始。原版 [`truncateToFit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L333-L357) 也保留完整试装结果。错误写法 `low = end+1` 在同一个多字节字符中间可能不前进。

[Go 参考实现](../go/learn/47_budget.go) 的 `FitRule` 需要外框大小随前缀单调不减。比如从 9 到 10 字节时，长度标记本身也多占一个字符。如果你只减一次固定头长，就会在这里越界。

## 第二步　把原版的两个上限分开

原版 [`readBounded`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L387-L410) 用 `maxSourceBytes` 决定可否取得**完整源文件**。这里 151 个“甲”占 453 字节，可以读。把源上限改成 452 就连候选正文都拿不到。`maxBytes` 则是组装给模型的文本预算。超出时原版先丢较宽泛的整份文件，最后才压缩最具体的一份。[`markerText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L303-L313) 会把省略了什么、裁短前后各多少字节也写进提示。

关键分支在 [`renderInstructionChains`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L440-L464)。先试整体，放不下且同时存在全局和项目说明时，分成两组独立试装。最后合并为一段，共用一次开场和外框。合并后还要检查两倍上限。

| 部分，单位为 UTF-8 字节 | 全局单算 | 项目单算 | 合并 |
| --- | ---: | ---: | ---: |
| 省略与截断标记 | 90 | 99 | 141 |
| 开场说明 | 235 | 235 | 235 |
| 全局路径标题和 19 个 g | 59 | 0 | 59 |
| 项目路径标题和 6 个甲 | 0 | 48 | 48 |
| 首尾标签、换行和段间空行 | 41 | 41 | 43 |
| **合计** | **425** | **423** | **526** |

`CLAUDE.md` 留 18 字节后只剩 2 字节，塞不下第七个“甲”。这里 526 既不等于 425，也不等于两份成品直接拼在一起的 848。这是一次特定输入的输出长度，换成不同路径还会变。

## 进阶实作　在完整码点处截断

```sh
go run ./cmd/learn -deep 47
go test -overlay=./_deep47/overlay.json -v ./internal/instructions -run '^TestDeep47'
```

[进阶测试](../go/internal/instructions/deep47_test.go) 中第一项枚举截止字节，第二项直接跑运行时渲染器。补 [Go 的 Prefix 和 chain](../go/internal/instructions/render.go)，再对照 [TS 的 prefix 和 fit](../ts/instruction-text.ts)。试着只对可见的六个“甲”计算版本，测试也会失败。下次检查的是磁盘上完整 453 字节的原文，若存的是节选摘要，每轮都会误报更新。

用下面的命令单看计算结果。想复核原版、Go 和 TS 的实际请求，见[项目说明的三方验证](../docs/original-dsh.md#项目说明怎样进入下一步)。

```sh
go test -v -count=1 ./internal/instructions -run '^TestDeep47TwoBudgets$'
```

[46 两份说明内容一样，究竟保留哪份](46-siblings.md) ← [全书目录](README.md) → [48 读到子目录，哪一步开始看到新规则](48-touched.md)
