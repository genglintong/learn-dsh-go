# 71 任务清单太长，提醒先保留哪几行

一张很长的任务清单，前二十项都做完了，第二十一项才是眼下要修的价格错误。直接从开头截取，最希望模型看见的内容正好被裁掉。假如从当前任务开始往后截，又看不见上一步已经验证了什么。

## 用五张写了长度的纸条做实验

在 `go` 目录运行，先读 [Test71](../go/learn/71_excerpt_test.go)，再打开 `_work/71_excerpt.go`。

```sh
go run ./cmd/learn 71
go test -v ./_work -run '^Test71'
```

先不写完整提示。把每一行连同换行需要的单元数记成 `[1,3,4,2,5]`。下标从零数，第一条没完成的工作在下标 2。已为说明和遗漏提示预留空间，剩余为 `room`。

1. 先试中间那张，成本 4。如果放不下，直接返回空区间。此时跳过关键任务去挑更便宜的后面几项，会歪曲工作进度。
2. 再试它前面的那张，成本 3。能放就保留它，哪怕往后还可以塞入更短的项。
3. 往右一张一张地拿，遇到放不下的就停。最后往左补更早的几项。整个过程只移动左右边界，不能在清单中间跳过某一项。

| 可用单元 | 取到的下标 | Go 的 `[lo:hi]` | 剩余 |
| ---: | --- | --- | ---: |
| 3 | 无 | [0:0] | 3 |
| 6 | 2、3 | [2:4] | 0 |
| 7 | 1、2 | [1:3] | 0 |
| 9 | 1、2、3 | [1:4] | 0 |
| 10 | 0、1、2、3 | [0:4] | 0 |
| 14 | 1、2、3、4 | [1:5] | 0 |

重点观察 **6 变 7**。空间多了一格，原来可见的下一项却消失了。这里有明确的优先顺序，所以不能写一条“额度越大，之前的所有行都还在”的测试。

对照[Go 参考实现](../go/learn/71_excerpt.go)，用下标移动代替反复向切片头部插入元素。试着先取右侧，再考虑左侧，下标 2 的前项会在 `room=7` 时丢掉。

## 原版 DSH 怎样算出每张纸条的成本

先看 [`renderReminder`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L66-L75)。已有完整清单能放下时直接返回，不需要附上“有遗漏”的提示。否则扣除 [`MIN_REMINDER_CHARS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L38-L48)，它由固定开头、遗漏说明、尾标记和换行组成。仍按第 65 章讲过的 UTF-16 单元计数，这次**不换算成 token**。

接着看 [`take`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L76-L85) 和 [`adjacent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/reminder.ts#L86-L100)。一行类似 `3. [pending] "🚙"`，前面还有一个换行。序号来自完整列表，不能因前两项被裁掉就变成 `1.`。如果输入中有实际换行，JSON 字符串编码会把它变成两个字符 `\n`，因此先编码再计算。

## 进阶实作　同时保留行号和表情

```sh
go run ./cmd/learn -deep 71
go test -overlay=./_deep71/overlay.json -v ./internal/progress -run '^TestDeep71'
```

[进阶测试](../go/internal/progress/deep71_test.go)

用 [Go 的 Excerpt](../go/internal/progress/schedule.go) 与 [TS 的 due](../ts/sdk-todo.ts) 各读一次同一份测试。这里第一项和末项故意很长，中间是 `ok`、`🚙`、`next`。把额度设为刚好容纳三行和固定提示，再减一个单元，应该丢掉完整的 `next` 那一行。再将额度降到最低，关键行完全放不下，只剩说明，告诉代理要重建或清空表，不能猜被省略的内容。

最后试一份只有单行的短清单。这次要去掉遗漏声明。两条看起来对称的路径，实际上需要先判断完整清单，再尝试保留片段。

[70 新回合面板空了，提醒为什么还记得上次的任务](70-turnscope.md) ← [全书目录](README.md) → [72 参数顺序变了，还算同一次工具调用吗](72-keyorder.md)
