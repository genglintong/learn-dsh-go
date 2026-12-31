# 31 第二处改不了，第一处该不该写

文件 `a` 原来只有一行 a。上章同一次更新中的两个片段想把 a 先改成 b 再改成 c，第二段被拒。这次把它改写成两项操作。

```diff
*** Begin Patch
*** Update File: a
-a
+b
*** Update File: a
-b
+c
*** End Patch
```

这次可以成功。第 2 行和第 5 行分别开始一项独立的更新。**同一项里的各段共用一份原文。后一项操作要接着前一项通过检查的结果往下做。** 关键是把中间的 b 存在哪里。

## 1　先写一个会把答案弄错的循环

在 `go` 目录运行，先读 [Test31](../go/learn/31_preview_test.go)，再打开 `_work/31_preview.go`。

```sh
go run ./cmd/learn 31
go test -v ./_work -run '^Test31([^0-9]|$)'
```

起始实现遍历请求，每次都从 `files[op.Path]` 取旧内容。在这份输入里第二次也只能拿到 a。另一条看起来很直接的路是每完成一项就更新 `files`。试想最后一项失败，调用方交给你的文件已经变了，怎样才能保证整批预检失败时一个字都不动？

原版 DSH [`executePatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/patch/index.ts#L22-L36) 先解析和规划，再预检，只有没有拒绝项才进入提交。给 Go 的 `Preview` 画三张表，每一张只回答一个问题。

| 变量 | 初始 | 操作一通过 | 操作二通过 |
| --- | --- | --- | --- |
| `files`，外部看到的输入 | a | a | a |
| `draft`，下一项要读什么 | a | b | c |
| `ready`，以后要执行什么 | 空 | a → b | a → b，b → c |

原版的 [`Preflight`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/patch/preflight.ts#L21-L40) 只在第一次碰到某条路径时读取它。练习里的文件少，可以直接用 `draft := map[string]string{}` 和 `maps.Copy(draft, files)`。如果只写 `draft := files`，两个变量会指向同一个 map。请故意写一次，观察最后哪条断言报错。

## 2　让一个路径在草稿里经历创建、更新和删除

先只完成添加。新内容进入 `draft[op.Path]`，并把 `PreparedFile{Before: before, After: op.New}` 连同路径、种类追加到 `ready`。再做更新，先确认文件存在，把旧文本拆成行，用第 30 章的 `FindLine` 找到要改的那一行，命中后用 `strings.Join` 组回去。本练习以不含末尾换行的短文本为例。

最后做删除。文件内容可能就是空串，读取 `before, exists := draft[op.Path]` 中的 `exists` 才能区分。每次只在当前操作通过时改草稿。一旦失败，记下序号并 `continue`，**不要让被拒的内容进入下一项**。对照[Go 参考实现](../go/learn/31_preview.go)。

去读 [`simulate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/patch/preflight.ts#L86-L122)，再定位它调用的 [`publish`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/patch/preflight.ts#L73-L83)。这里的接收者是预检对象，写的是一张状态表。第 28 章 `target.publish` 的接收者持有目录句柄，会真的写文件。读 Go 源码时每次看到 `publish`，都先问它的接收者拥有什么。

## 3　让第三项也报错

下面这份补丁来自 [共享对照实验](../tests/contract.mjs)。文件 `sum.txt` 里是 `before`，模型先成功读过它，目录 `newdir` 还不存在。

```diff
*** Begin Patch
*** Add File: newdir/file
+never
*** Update File: sum.txt
@@
-absent
+after
*** Update File: sum.txt
@@ wrong context
+line
*** End Patch
```

先遮住答案，自己给每一项标出**操作序号、操作头所在行、出问题的片段行**。原版 [`preflightPatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/patch/preflight.ts#L146-L157) 会继续检查其余项。[`refusalError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/apply-patch-output.ts#L46-L57) 把问题按输入顺序编排，保留第一项错误的机器码。

| 操作 | 头所在行 | 出错片段 | 结果 |
| --- | --- | --- | --- |
| 1 新建 | 2 | 无 | 草稿里出现 `newdir/file` |
| 2 更新 | 4 | 5 | `oldLines` 里的 absent 不存在 |
| 3 更新 | 8 | 9 | `context` 里的 wrong context 不存在 |

模型会读到 `Patch rejected before any change (2 problems)`。机器码是 `FS_PATCH_MISMATCH`。目录里只能剩下原来的 `sum.txt`。检查文件没生成还不够，连父目录 `newdir` 都不能提前建。

在仓库根目录运行 SDK 场景。测试还故意让模型没读文件就删除、尝试移到原路径、送入没有结束标记的请求。比较四种错误的来源。

```sh
npm run build
node --test --test-name-pattern='SDK project .*rejects a malformed' tests/contract.mjs
```

## 进阶实作　为移动同时准备两个路径

回到 `go` 目录。

```sh
go run ./cmd/learn -deep 31
go test -overlay=./_deep31/overlay.json -v ./internal/project -run '^TestDeep31([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep31_test.go) 一边读取 `p.shadow`，一边列出实际临时目录，确认整个预检期间没有创建过任何东西。打开 `_deep31/patch_plan.go` 的 `simulate`，把下列顺序写出来。

1. 同一个路径移到自己，直接拒绝。用 `inspect` 检查源。目标已存在时也要检查它的写入条件，读过源不能推出已经读过目标。
2. 在来源文本上调用 `applyHunks`。出错原样返回，两条路径都不能改。在转换换行之后核对最终大小。
3. 成功时令来源在草稿中缺席、目的地带有新文本。保持真实磁盘版本记录和当前会话的已读记录不变。再让一条更新使用刚刚移到的新路径。

比较 [Go plan](../go/internal/project/patch_plan.go) 与 [TS simulate](../ts/project-patch.ts)。Go 入门函数遇到任何问题就返回空计划。运行时还保留通过检查的候选与问题列表，外层 `Session.patch` 必须先看问题列表。把检查移到提交之后，第一项就可能先写到磁盘。

这份预检只说明检查时看见的条件成立。如果预检通过的一瞬间另一位编辑者保存了文件，接下来还剩哪道防线？

[30 同一段出现两次，补丁该改哪一处](30-match.md) ← [全书目录](README.md) → [32 已经写了一项才失败，怎样告诉模型](32-commit.md)
