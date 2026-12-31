# 41 哪一条提示能进入下一次请求

模型在一条回复里要求读三个文件，调用 ID 依次为 `a b c`。`c` 最先读完，`a` 的两个检查命令各自给了一段提示。现在要拼下一次请求。你会先发 `c` 的结果，还是先发 `a` 的第一段提示？

两种都不行。沿用[第 12 章](12-batch.md)的结算次序，先写三个工具结果，再按调用次序交付提示。同一调用的两段提示属于一条消息。

## 1　写出第一份会失败的日志

在 `go` 目录运行，先读 [Test41](../go/learn/41_hints_test.go)，再打开 `_work/41_hints.go`。

```sh
go run ./cmd/learn 41
go test -v ./_work -run '^Test41([^0-9]|$)'
```

给 `a` 两段提示 `one` 和 `two`，`b` 没有提示，`c` 有 `three`。测试用加号把**同一条消息的内容块**显示在一起。它不会把加号发给模型。

```text
错误    a  one+two  b  c  three
期望    a  b  c  one+two  three
```

错误版本每次 `commit` 后立刻 `enqueue`。这样一条来自检查程序的普通消息就插在工具结果中间。下一次请求哪个块对应哪个调用，会依赖接收端能不能替你重排。

把函数改成两次循环。

1. 迭代模型给的 `order`。不要用 `range hints` 来决定顺序。Go 的 map 不保证遍历次序，且 `b` 根本没有提示。
2. 先调用 `commit(id)`。如果失败，记下错误并跳出循环。**此处用 break**。已经成功提交的那一段提示还没发。
3. 提交成功才查这个 ID 的提示。用 `slices.Clone` 保留当前内容。测试在提交 `b` 时会修改 `a` 的原切片。
4. 遍历收集好的 `[][]string`，每一项只调用一次 `enqueue`。遇到入队失败立即返回错误。正常发完后返回前面保留的提交错误。

看[Go 参考实现](../go/learn/41_hints.go)。把失败点换成 `c`，现在只能看到 `a b one+two`。若 `a` 的内容是一次读取失败，但这个失败**已经成功写入日志**，它仍然可以附加「请换个文件」这条提示。这和写日志本身失败是两回事。

## 2　原版 DSH 如何保证这个顺序

从 [`commitReady`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L138-L150) 的 `committed` 下标开始。先等当前格子，再让管道完成这一次后处理。读完 [`BatchSettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L237-L269) 里相邻的两个动作。它先向会话追加 `tool/result`，成功后才把附加消息放入本批结果。交换这两行，在日志写失败时就会多发一条提示。

[`contextFrom`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L200-L205) 将多个检查命令给出的文本包装为一条 `role: user` 的消息，`source.kind` 为 `hooks-claude-code`。这个角色描述消息如何送进模型，来源回答是谁提供的。两段文本仍然是两个块。

最后读 [`additionalContexts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L569-L587)。正常完成后进入 `next-step`。若批次抛出带部分结果的错误，只接收已完成部分。Go 的 [settle 和 executeToolBatch](../go/harness/runtime.go) 与 [TS 的 commit 和 finally](../ts/runtime.ts) 都先交付已提交的提示，再向外传递错误。若存储持续不可用，入队也会失败，不能承诺这些提示已落盘。

## 3　让第二次追加真的返回错误

在 `go` 目录执行这个短测试。

```sh
go test -v -count=1 ./harness -run '^TestReviewCommittedPrefix$'
```

[故障注入](../go/harness/review_test.go)用真实的 Go 工具循环，在第二个 `tool.result` 回调里返回 `write failed`。只接纳 `a` 和 `hint a`。曾经的实现先往临时切片放提示再调用观察者，所以还会出现 `hint b`。这是课程实现的故障实验，原版的同一失败点按源码对照。

仓库根目录再跑三次正常读取，其中一次找不到文件。看[共享实验](../tests/contract.mjs)的 `reviews denied and failed outcomes`。程序分别核对工具 ID、SDK 消息来源和模型实际收到的块顺序。

```sh
npm run build
node --test --test-name-pattern='SDK post .*reviews denied|SDK review TypeScript' tests/contract.mjs
```

## 进阶实作　保持一条消息里的多个文本块

```sh
go run ./cmd/learn -deep 41
go test -overlay=./_deep41/overlay.json -v ./cmd/dsh -run '^TestDeep41([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep41_test.go)改的是 [sdkHookMessage](../go/cmd/dsh/sdk_approval.go)。不要用 `strings.Join` 把提示粘在一起。用新 ID、新的内容切片和每一项的地址创建消息。连续构造两次，ID 必须不同。传给 `prompt()` 时应被拒绝，这条提示不能冒充用户主动发起的新回合。

[40 检查拒绝了，文件为什么还在](40-redact.md) ← [全书目录](README.md) → [42 输入检查还没结束，目录已经变了](42-propose.md)
