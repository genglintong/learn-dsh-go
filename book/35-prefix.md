# 35 只写下一半输入，再重启一次会怎样

上一章把被取走的 a、b 全部还了回去。把退出位置往后挪到 `step/start` 的下一行。此时模型可能还没收到任何字节。既然还没发出去，能否照旧把 a、b 放回去？

先把判断写下来。等会只差一行就要改变答案。

## 1　把同一份日志截成四个长度

```text
01  agent/inbox/spliced    取出 a、b          ← claimed
02  step/start             开始第 2 步        ← opened
03  user/message           a                 ← partial
04  user/message           b                 ← recorded
```

实际日志还可能有系统消息或请求元数据。表里保留了和两条被认领输入相关的记录。原版 DSH 先在 [`preStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L285-L310) 提出一批输入，组装提示词，再决定是否进入这一步。到 [`inboxProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L94-L119) 里只看 `step/start` 分支。它清掉 `pending`，完全不需要先数 `user/message`。

| 最后一行 | 放回队首 | 能从历史找回 | 已开步却缺记录 |
| --- | --- | --- | --- |
| 01 | a b | 空 | 空 |
| 02 | 空 | 空 | a b |
| 03 | 空 | a | b |
| 04 | 空 | a b | 空 |

最后一列是我们排错时要报告的缺口。原版没有一个叫 `Unrecorded` 的新队列。看不到 b 的记录，既不能说模型一定看到过 b，也不能假造一条已经执行的请求。原版对这种截断前缀不自动补送 b。这个行为有代价，跨这个窗口不能承诺消息一定被处理一次。

## 2　在 Go 里只接收合法的前缀

在 `go` 目录运行，先读 [Test35](../go/learn/35_prefix_test.go)，再打开 `_work/35_prefix.go`。

```sh
go run ./cmd/learn 35
go test -v ./_work -run '^Test35([^0-9]|$)'
```

`InspectCut` 的第三个参数已经过滤了运行时上下文，专门装这批输入的 ID。先用 `opened` 分成两支。

- 还没开步时，若已有输入记录，就返回错误。其余情况复制认领列表到 `Requeue`。
- 已经开步时，先验证记录条数不超过认领条数，再取对应长度的前缀。把两段交给 `slices.Equal`。只有顺序相同才把已记录和未记录的部分分别返回。

试一下 `claimed=[a,b]`、`recorded=[b]`。两个 ID 都认识也要拒绝，因为 b 不能越过 a。再试 `recorded=[a,b,c]`。如果先切片再检查长度，就会越界。起始文件没有使用的 `errors` 和 `slices` 要自己导入。复跑后看[Go 参考实现](../go/learn/35_prefix.go)。

## 3　为什么要读修复后的日志两次

第一次读到 `partial`，Go 的 `repair` 会补齐步骤结束和回合中断。原版 [`openTurnClosers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53-L78) 也跟踪最近没关上的步骤。沿着 [`interruptedTurnClosers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L203-L211) 找到 `reason.kind`，这一步给的是 `interrupted`。

第二次打开，Go 的旧代码在 `step/end` 处发现 `notices` 还剩 b，直接报 `session_corrupt`。第一次修复写出的文件，自己再也读不进去了。有人会建议把这一行检查删掉。先问一下，如果后面跟的是 `turn/end completed`，是否也应该接受？

现在的 [Go lifecycle](../go/cmd/dsh/sdk_recover.go) 先保留 `partialStep`。没有回答的残缺步骤可以收口，后面只能按中断结束。若下一条边界继续开步，或宣称整个回合正常完成，仍然报错。[TS lifecycle](../ts/sdk-recover.ts) 也把检查分到了两个边界。这个额外判断是课程端的完整性检查。

## 进阶实作　读懂第二次重启

```sh
go run ./cmd/learn -deep 35
go test -overlay=./_deep35/overlay.json -v ./cmd/dsh -run '^TestDeep35([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep35_test.go)里有第五种输入 `false-complete`。它只修改收尾原因。保留对正常轮次、步骤递增和未结工具的检查，再把“有剩余消息”这个判断推迟到看见回合结束原因。不要通过补写 b 让测试通过。

在仓库根目录运行下面两条。先在阅读器中选“只写第一条”，写下预测，再去看子进程结果。

```sh
npm run build
node --test --test-name-pattern='SDK recovery .* resumes a relay batch' tests/contract.mjs
```

脚本只改测试临时目录中的文件。它从实际写出的完整事件保留不同长度的前缀，检查第一次修复、下一次模型请求和第二次重启。前缀实验可以稳定验证读取逻辑，不能用来估计现实中每种故障发生的概率。

再把场景向前推一步。如果模型已经开始使用工具，甚至已经把文件改了，光看输入条数还能判断是否应该重试吗？先把文件工具交到子任务手里。

[34 两条消息已经出队，模型还没开始](34-reclaim.md) ← [全书目录](README.md) → [36 同一份代码，子任务能借用父任务的读取记录吗](36-worker.md)
