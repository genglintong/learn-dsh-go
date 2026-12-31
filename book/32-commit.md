# 32 已经写了一项才失败，怎样告诉模型

把下面三项交给第 31 章的预检。起点是一个空目录，每个完整路径看起来都能创建。请先猜最后 `ls` 能看见几个文件。

```diff
*** Begin Patch
*** Add File: blocker
+a file
*** Add File: blocker/inside
+unreachable
*** Add File: never
+unreachable
*** End Patch
```

第一项把 `blocker` 建成了普通文件。第二项需要它是一个目录。预检按完整路径保存文件草稿，没有模拟一棵完整的目录树。只有正式建立父目录时才发现冲突。这是原版 DSH 和课程端都能稳定复现的中途失败，无须碰运气等磁盘写满。

## 1　记录真正调用过谁

在 `go` 目录运行，先读 [Test32](../go/learn/32_commit_test.go)，再打开 `_work/32_commit.go`。

```sh
go run ./cmd/learn 32
go test -v ./_work -run '^Test32([^0-9]|$)'
```

先只读测试里的 `publish` 参数。它是一段函数，收到一个变更就把路径记入 `called`，轮到指定的序号就返回错误。用假的写入者，可以精确安排错误出现在第一项、第二项或最后一项之后。

起始代码会遍历全部操作，并把每一项都加进 `Done`。第二步失败后，第三步若成功还会把 `Err` 覆盖成 nil。改掉这个循环。

1. 顺序逐项调用，每完成一项才把它的路径放进 `Done`。同一条路径出现两次也要记两次。
2. 第 `i` 项报错时，把路径和原始错误存进 `Failed`、`Err`。从 `ready[i+1:]` 取出尚未开始的路径，放入 `Skipped`。
3. **立即返回。** 跑测试，逐个核对 `called` 和 `Done`。尝试过的第二项不属于已完成，也不属于未执行。

对照[Go 参考实现](../go/learn/32_commit.go)和 [`commitPatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/patch/execute.ts#L40-L68)，原版先把所有项标成 `skipped`，实际执行后再替换相应记录。两种写法都必须留下足够证据，才能说明错误发生前到底改过什么。

## 2　把错误放在第一项和第二项各试一次

| 失败发生在 | 磁盘可能有什么 | 下一轮该知道什么 |
| --- | --- | --- |
| 解析或预检 | 未发生本次变更 | 改正语法或补充依据后再试 |
| 第一项提交前，确定没有任何效果 | 未发生本次变更 | 让错误码抵达调用方 |
| 第二项开始，第一项已提交 | 第一项留下了结果 | 已完成、失败与未执行各是哪一项 |
| 外部服务中断，无法证明结果 | 可能已改 | 先查实际状态，不能断言失败就等于没写 |

原版 [`patchToolValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/apply-patch-output.ts#L66-L83) 特意给第一项无副作用失败留了一条错误通道。已经产生效果时，简单返回 `error` 会让调用方丢掉成功的部分。阅读 [`renderPatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/apply-patch-output.ts#L105-L130)，找出不同状态分别写给模型的文案。上面的真实例子会让模型看见下面这种结构。为便于读，把临时目录缩写成 `<cwd>`，省略系统相关的报错细节。

```text
Patch stopped after 1 of 3 operations.
Completed:
A <cwd>/blocker
Failed:
- operation 2 (add <cwd>/blocker/inside, patch line 4): …
Not executed:
- operation 3 (add <cwd>/never)
```

它能有一条正常的工具结果，同时 `meta.stopped == true`。如果调用方只排查 `error != nil`，它就可能向用户误报“全部完成”。[`patchPresentationMeta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/apply-patch-output.ts#L136-L149) 单独组织给客户端的差异。新建文件没有可比的旧内容，`diffs` 可能是空的，即使磁盘上已经多了一个文件。

## 3　去真正的目录里验证

回到仓库根目录。使用 SDK 测试的临时目录，命令结束后自动清理。

```sh
npm run build
node --test --test-name-pattern='SDK project .*(stops mid|preflights the entire|reads one original|gates a patch)' tests/contract.mjs
```

在 [共享测试](../tests/contract.mjs) 分别找到这四个场景。

- `stops mid` 检查目录里只有 `blocker`，内容为 `a file` 加换行。第一项留下了，第三项确实没跑。
- `preflights the entire` 先移动一个 Windows 换行的 Go 文件，再删除旧文件、新建文件、再次更新刚创建的路径。对照 [`completedLines`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/apply-patch-output.ts#L93-L103)，显示顺序是新增、修改、删除。执行顺序仍按请求，移动显示目的地。
- `reads one original` 把上章的 a → b → c 从两个片段改成两项更新。成功时收到两个差异，第一项的 `newText` 刚好等于下一项的 `oldText`。
- `gates a patch` 先拒绝覆盖，再由 Hook 拦截编辑，接着只允许一次补丁，最后拒绝删除。每次批准之前都要检查文件还保持原样。Hook 的命令由测试固定。模型只申请工具，不能挑选审批程序。

还有一类比“第二项失败”更难报告的故障。看 [`moveFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/index.ts#L330-L362) 的顺序。移动先把目的地写好，才会删掉来源。若来源无法删除，一项操作内部就已经产生了部分效果。此时先读两个路径，不能假设移动完全失败，也不能盲目删掉来源。

## 进阶实作　在预检后插入外部修改

返回 `go` 目录。

```sh
go run ./cmd/learn -deep 32
go test -overlay=./_deep32/overlay.json -v ./internal/project -run '^TestDeep32([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep32_test.go) 用真实文件把时间拆成两半。预检读到 `one` 后，测试先写入 `another editor`，然后才调用你的提交函数。第一次把该文件放在操作一，第二次在它前面加一次创建。

在 `_deep32/patch_commit.go` 写 `plan.commit`。先处理空操作，再按顺序调用 `execute`。看清返回的两个值。`partial` 代表移动已有部分效果，`problem.Code` 代表这一步的错误。首项失败且无已知效果时用 `refuse`，其他失败交给 `stoppedLines`。每提交完一项，`record` 要先反映真实的新版本，不能再拿预检的旧版本做下一项检查。

比较 [Go 的提交与结果](../go/internal/project/patch_commit.go) 和 [TS 的 runPatch](../ts/project-patch.ts)。课程版在预检保存本地候选，提交重新比对版本。上游由 provider 在提交时再次读取并应用片段，还表达远端执行结果未知的情况。这里验证的是本地、结果可检查的路径。没有跨文件事务，也没有实现原版全部远程失败语义。

## 4　回到报价任务，设计一次有依据的重试

假设第一项把 `price.go` 改好了，第二项准备把验收摘要写进一个被同名文件挡住的目录。下一条消息里不要直接重发整份补丁。让模型先读回价格函数，独立验证 `Total(3)`，再确认目录冲突。对已经正确的第一项不再发写请求。若解决冲突需要移除已有文件，先取得这项操作的授权。

至此，模型提出修改、工具检查前提、宿主审批、文件系统提交、独立程序验收，各自都有可检查的输出。重新跑 [第 29 章的真实修复实验](29-observe.md)，现在你能指出其中哪些错误可以自动重试，哪些需要先向用户说明现状。

想把本章接回可运行的 Agent，在 `go` 目录执行 `go run ./cmd/clinic -patch`。阅读 [UpdatesOnly](../go/internal/project/patch_parse.go) 和 [宿主侧的 allowed](../go/cmd/clinic/main.go)。把请求的第一项改成合法更新，第二项夹带删除，为什么检查字符串开头会放过它？运行 `go test -v ./cmd/clinic -run '^TestClinicNoExtraTarget$'`。

[31 第二处改不了，第一处该不该写](31-preview.md) ← [全书目录](README.md) → [33 显示已送达，消息就能从日志里找回吗](33-relay.md)
