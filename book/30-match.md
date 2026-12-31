# 30 同一段出现两次，补丁该改哪一处

第 27 章遇到两个命中会拒绝 `edit`。假设现在要改的是最后一处，而且前后行也几乎一样。模型可以把这项约束写在一份补丁里。

先准备这四行。第 2 行末尾有三个空格。阅读器可以在“优先精确”和“只找末尾”之间切换。

```go
lines := []string{"header", "soft   ", "soft", "last"}
```

要把 `soft` 换成 `exact`。如果从上到下取每行，先 `TrimSpace` 再比较，哪一行会中？真正的原版 DSH 会选第 3 行。差别只在两层循环的顺序。

## 1　把“放宽条件”放到外层

在 `go` 目录运行，先读 [Test30](../go/learn/30_match_test.go)，再打开 `_work/30_match.go`。

```sh
go run ./cmd/learn 30
go test -v ./_work -run '^Test30([^0-9]|$)'
```

起始实现把第 2 行当成第一处命中，测试失败。在 `FindLine` 里先保留最严格的一次扫描。第一遍必须把剩余区域全部检查完，没有精确命中才进入第二遍。

| 遍次 | 对候选行和要找的行都做什么 | 为什么出现在这里 |
| --- | --- | --- |
| 1 | 保留原样 | 不让相似文本抢走精确位置 |
| 2 | 只去尾空白 | 避免过早抹掉缩进 |
| 3 | 去两端空白 | 允许缩进已经变化 |
| 4 | 额外统一特定标点和空格 | 处理弯引号、长短横线等输入差异 |

原版 [`MATCH_PASSES`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch/src/apply.ts#L21-L35) 列出了具体转换范围。小练习写前三项，第四项留在真实实现。用 `[]func(string) string` 装转换函数，外层选函数，内层从 `start` 开始查找。第一个成功的下标立即返回，三遍都未命中返回 -1。去[Go 参考实现](../go/learn/30_match.go)核对 `start` 是零基下标，模型 `read` 里的行号则从 1 开始。

再把 `eof` 设成 true。寻找单行时只比较文件最后一行，此例最后是 `last`，所以失败。原版 [`seekSequence`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch/src/apply.ts#L36-L49) 寻找多行时唯一允许的起点是 `len(lines)-len(pattern)`。即使最后一处候选在当前搜索游标之前，末尾锚点仍优先。换成 `[]string{"x","x"}` 再试，应该命中下标 1。

## 2　读懂模型发来的文本

切到 [包含补丁的配置](../examples/project.patch.yml)。模型调用的工具名为 `apply_patch`，唯一的正文参数是 `input`。下面展示解出 JSON 字符串之后的样子，开头没有额外的空行。

```diff
*** Begin Patch
*** Update File: note.md
@@ header
-soft
+exact
*** End Patch
```

把这份输入交给 [Go parsePatch](../go/internal/project/patch_parse.go) 和 [`parsePatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch/src/parse.ts#L140-L166)。不要急着打开 `note.md`。语法错误应该在接触目标之前就报告。

1. 第 2 行创建 `update` 操作，路径是 `note.md`。如果要移动文件，在第一段内容之前紧跟 `*** Move to: lib/note.md`。
2. 第 3 行 `@@ header` 创建一个片段，记录起始行号 3。先寻找 `header`，然后从它后面查找旧文本。`header` 本身不参与替换。
3. `-soft` 只进旧行，`+exact` 只进新行。如果在这里加一行 ` last`，开头空格代表上下文，`last` 要同时出现在两边。对照 [`readUpdate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch/src/parse.ts#L89-L118)，别用一次 `TrimSpace` 把有语义的前缀剥掉。
4. 删除最后一行再解析一遍。现在最后读到的是第 5 行，错误码应为 `PATCH_SYNTAX`。这说的是补丁输入第 5 行，和文件有几行无关。

假如把 `*** End of File` 插在 `+exact` 后面，四行的例子就无法匹配了。补丁的旧行只有 `soft`，而文件以 `last` 结尾。若要让这份补丁成立，应该把哪一行作为上下文也带上？

## 3　同一项更新中的第二段能看到第一段新写的行吗

```diff
*** Begin Patch
*** Update File: a
-a
+b
@@
-b
+c
*** End Patch
```

文件原来只有一行 `a`。如果边找边改，先把 a 变成 b，后来那段似乎也能命中。但这会掩盖模型针对旧文件写错了第二个位置。[`applyHunks`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch/src/apply.ts#L65-L93) 对每段都查原文，只记录起点、消耗的原行数和拟写的新行。第二段找不到 b，整个 Update 拒绝。错误定位到补丁第 5 行的 `oldLines`。

所有位置验证通过以后，[`replacements.sort`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch/src/apply.ts#L103-L116) 按原坐标排好，再从右往左应用。假设原第 2 行要扩成三行，第 9 行还要改一个字。先改第 2 行会把旧的第 9 行挤到第 11 行。先做右边那项就没有这个问题。相同位置的两个纯插入，也要保留输入中的次序。

```sh
go test -v ./internal/project -run '^TestPatch(GrammarAndOutput|Syntax)$'
```

[语法与文本测试](../go/internal/project/deep30_test.go) 还覆盖纯插入、缺少末尾换行、移除最后一行和带引号的 EOF 包装。包装中的字符只做文本识别，没有交给 Shell 运行。

## 进阶实作　把一行扩展为一段

```sh
go run ./cmd/learn -deep 30
go test -overlay=./_deep30/overlay.json -v ./internal/project -run '^TestDeep30([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep30_test.go) 希望你补的是 `_deep30/patch_match.go` 中的 `seek`。保留 `matchSequence`，它已经负责查找连续的整段行。空模式直接返回当前游标。先拦住比原文还长的模式，再计算尾部起点，避免负下标。普通查找使用 `lines[start:]`，成功时把切片下标换回原文下标。

对照 [Go applyHunks](../go/internal/project/patch_match.go) 和 [TS patchText](../ts/project-patch-text.ts)。沿着带弯引号的测试，把每一轮的 `pass` 和命中的下标写在纸上。进一步读 `matchSequence`，观察当上下文有很多重复行时，它如何保留已经匹配过的前缀。

下一章把同一份输入拆成两项单独的 `Update File`。第二项应该看见第一项写出的 b 吗？这正好是“同一项里的两个片段”和“两项连续操作”的分界。

[29 两个人都读过旧价，谁可以改](29-observe.md) ← [全书目录](README.md) → [31 第二处改不了，第一处该不该写](31-preview.md)
