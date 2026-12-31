# 27 把加法改成乘法，为什么要先数一遍

上章已经读到了 `func Total(q int) int { return q + 7 }`。让模型提出修改时，它说“把 `q` 换成 `n` 就好”。这个动作真的修了价格吗？先不谈业务。在这一行里，`q` 出现了几次？

```go
func Total(q int) int { return q + 7 }
```

只改第一个会让返回表达式指向不存在的变量。连两个一起改，程序能编译，总价仍然是 10。这一章先让工具只执行明确的操作。业务对不对交给第 29 章的独立测试。

## 1　把第一次失败缩小到一行

在 `go` 目录运行，先读 [Test27](../go/learn/27_literal_test.go)，再打开 `_work/27_literal.go`。

```sh
go run ./cmd/learn 27
go test -v ./_work -run '^Test27([^0-9]|$)'
```

起点用 `strings.Replace(before, old, next, 1)`。跑完后盯着 `old old` 那条。函数给出了一份看似合理的结果，调用方却没说要改哪一个 `old`。原版 DSH 的 [`parseEditArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/edit.ts#L47-L62) 先检查参数，拒绝空的 `old_string` 和完全相同的新旧字符串。要知道匹配了几次，还得等文件真正读进来。

在 [Go 的 Session.edit](../go/internal/project/mutation.go) 找到这两个阶段。参数检查早于磁盘操作，文本检查晚于版本检查。小练习只做后半段，在内存里接收一个已经解码的字符串。

## 2　先问有几处，再决定改不改

写下你准备接受的情况。在每行旁边补一个 `if`，然后重跑。

| 输入与选择 | 匹配数 | 期望 |
| --- | --- | --- |
| `aaa` 找 `aa` | 1 | 替成 `x` 得 `xa` |
| `old old` 找 `old` | 2 | 返回原文和 `ErrSeveralMatches` |
| 同上，明确请求全部替换 | 2 | 替成 `$&` 得 `$& $&` |
| `one` 找 `two`，允许全部替换 | 0 | 仍然返回 `ErrMissingText` |

第一个例子最容易分歧。上一次消耗了开头两个字节，第二次从最后一个 `a` 开始找。原版 [`countOccurrences`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L745-L757) 在每次匹配后越过整个搜索串。Go 可以直接用 `strings.Count`。别忘了先处理空串，标准库对空分隔符有自己的计数规则。

接着把两个拒绝条件写完。通过检查后，哪怕没有设置 `all`，也可以直接用 `strings.ReplaceAll`。想一想，能抵达这里的单次编辑最多还剩几个目标？

核对[Go 参考实现](../go/learn/27_literal.go)和 [`applyLiteralEdit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L853-L873)。原版使用拆分再连接。这样替换文本里的美元符号保留原样。课程的 [TS editText](../ts/project-files.ts) 用函数返回替换值，避免 JS 把 `$&` 当成“插回匹配原文”。Go 的字面替换天然符合这条约定。

## 3　回到那份 Go 文件

只传原始文本，不带 `read` 生成的行号。把改动收窄到一个能说明意图的表达式。

```json
{"file_path":"price.go","old_string":"return q + 7","new_string":"return q * 7"}
```

如果出错，看工具返回的机器码再决定下一步。

- `FS_EDIT_NOT_FOUND` 表示当前文本没有这段旧串。先核对路径、行号前缀和换行。多给一段上下文不一定会救活一段原本就不存在的文本。
- `FS_AMBIGUOUS_EDIT` 表示命中了多处。补上函数名或相邻行，缩小范围。只有任务确实要求全改，才应主动指定 `replace_all`。
- `FS_STALE_VERSION` 要先重读。有人可能已经改对了，盲目重复刚才的操作会覆盖新的意图。

去 [`editText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/index.ts#L270-L297) 圈出读旧文件、比版本、规范化、字面替换和恢复行尾的位置。课程 Go 在内存里统一用 LF，提交前按旧文件的换行习惯恢复。原文件是 `\r\n` 时，不能把只改一个符号变成整文件换行改动。

## 4　把改动展示给人

```sh
go test -v ./internal/project -run '^TestAppliedHunks$'
```

原版 [`computeHunkDiffs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/diff.ts#L35-L57) 借助行差异库，取每处变化附近的三行上下文。试着把两处变化之间的相同行从 6 改成 7。前一段保留三行结尾，后一段保留三行开头。间隔为 6 时两段相接，为 7 时中间出现一行不用显示的内容。

[Go Hunks](../go/internal/project/diff.go) 和 [TS hunks](../ts/project-diff.ts) 的测试还插入了 2,000 行。最早用“旧行数 × 新行数”做表，两处小改动就能让表超过预算，展示退化成整片原文。现在从改动步数出发，遇到相同的行就向前跳。试着在 `alignedRuns` 里观察 `d` 和 `x`，哪一个会变成几千？

这是交给客户端核对的证据。落盘文本由前面的替换函数给出。用 `go test -v ./internal/project -run '^TestSparseUnequalLengths$'` 分别试一次有偏移的两千行间隔和五十多万个换行。后者在拆分每一行之前就合成一块，避免为大量空行分配额外内存。重复行上的分块也未保证和上游库完全相同。

## 进阶实作　挡住过大的替换

```sh
go run ./cmd/learn -deep 27
go test -overlay=./_deep27/overlay.json -v ./internal/project -run '^TestDeep27([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep27_test.go) 在最后一例提供 4,097 个相同字符。每个都要扩成 4,096 字节。先算 `4097 × 4096`，结果比课程单次变更上限 16 MiB 大 4,096 字节。这是课程的本地保护，不能把这个数当成原版的默认设置。

在 `_deep27/mutation.go` 写 `Replace`。先用 `lf` 规范化查找串与替换串，再数匹配次数。如果每次增长 `growth > 0`，用 `count > (maxMutation-len(text))/growth` 判定超限，避免先分配巨大的结果。运行时失败返回空候选和错误，调用方不得提交。与入门函数“返回原文加错误”有意分开，读调用方确认两者都不会走到写入。

至此手中只多了一个字符串。假设下一行马上写到目标文件，写了一半磁盘报错，原来的内容还能读到吗？

[26 文件没读完，下一页从第几行开始](26-page.md) ← [全书目录](README.md) → [28 文件只写了一半，谁能看见](28-publish.md)
