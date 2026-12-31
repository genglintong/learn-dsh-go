# 85 任务完成了，该由谁告诉模型

测试刚结束。模型在等待 `job_output`，同时宿主又递进来一句“测试结束，输出 price”。同一份结果出现两次，接下来模型会不会重复行动？先让一张纸条代表“这次结束由谁交付”，传出去以后不能随意再复制一张。

## 第一步　把三个问题按顺序回答

1. 结算时是否有等待者，或模型自己刚要求停止？若有，优先用这次工具结果。曾经等过、现在已超时的调用不算。
2. 要发通知时，试装整个候选文本，包括编号、命令摘要、状态、换行和正文。按 UTF-8 字节量检查。装不下先提示取回，后续仍能读到原始增量。
3. 会话此时空闲吗，允许主动唤醒吗？开新回合要花一次模型请求。安静模式、会话忙或唤醒预算耗尽时都让下一步携带这条消息。

在 `go` 目录运行

```sh
go run ./cmd/learn 85
go test -v ./_work -run '^Test85'
```

在 `_work/85_jobnotice.go` 补全 `RouteCompletion`。先读[用例](../go/learn/85_jobnotice_test.go)，再对照[参考实现](../go/learn/85_jobnotice.go)。

读者实验中的 `InlineBytes` 只用来判断整条候选消息能否装下。把 `ok甲` 的预算从 5 改成 4，观察路由和是否携带正文两个返回值。再把 `Spent` 增加到 `Limit`，现在应该变化的是送达时机。`0` 表示没有配置唤醒上限，但正文预算设成 `0` 是关闭直送，要分开处理。

## 第二步　刻意制造一次抢读

在仓库根目录执行

```sh
node --test --test-name-pattern='SDK jobs Go (holds output|wakes an idle|retains one)' tests/contract.mjs
```

第一种情况，正文只有 `held` 四个字节，16 字节的通知额度依然装不下完整消息。宿主试装时已经读过输出。若直接丢弃那份暂存，下一次主动读取就会得到空串。第二种情况，两个命令先后完成，预算只有一次。第一个唤醒空闲会话，第二个进入下一步队列。第三种情况，工具直接读取抢在通知前，尚未交付的通知应当撤回。

### 静默完成，为什么还多发了一次模型请求

把两次实验中的作业改成完全相同的命令。命令先等一个叫 `release` 的空文件，看到后才输出 price。谁创建这个文件，决定完成通知到达的时刻。

1. 模型收到了后台作业的启动回执，先别让它答完。创建文件，等 `agent/inbox/spliced` 里出现通知，再放行模型回答。当前回合会继续消化这条输入，一共一个回合、三个步骤、三次模型请求。
2. 重新运行，在 `session/wait` 确认空闲之后才创建文件。安静投递不会自行唤起回合。仍是一个回合、两个步骤、两次模型请求。下一次用户输入才让排队的通知进入历史。

在仓库根运行 `node --test --test-name-pattern='SDK jobs Go quiet completion' tests/contract.mjs`。读[夹具中的两种释放时机](../tests/sdk-jobs.mjs)和 [Go 的入队决定](../go/cmd/dsh/sdk_jobs.go)。只用固定等待猜测工作什么时候结束，机器一忙，两条时序就会交换。判断是否被唤醒，记得同时数 `turn/start`。

## 第三步　原版 DSH 把暂存内容放在哪里

先看 [`awaited`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L416-L431)，它依据结算时的等待者决定要不要投递。[`inlineCompletionNotice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L154-L166) 检查装配完的消息。再翻到 [`pending`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L263-L284)，领出一条消息后仍可能因拒绝或撤销没能进入历史。只有 `user/message` 入账才能确认正文已经送到。最后看 [`spentWakes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L397-L414)，唤醒预算按所有者计算，人工输入真正被领取后才补回。

[Go 的 notice](../go/internal/jobs/output.go)负责试装，[会话适配器](../go/cmd/dsh/sdk_jobs.go)负责入队、唤醒和撤回。[TS 的 announce](../ts/jobs.ts)把相同决策交给 [jobHost](../ts/sdk.ts)。两边都要让读者能取回未能交付的文本，也要保证已经送出的内联正文不会再由主动读取重复返回。

## 进阶实作　用完整通知判断能否直送

```sh
go run ./cmd/learn -deep 85
go test -overlay=./_deep85/overlay.json -v ./internal/jobs -run '^TestDeep85'
```

在 `_deep85/output.go` 重建 [`notice`](../go/internal/jobs/output.go)，用[进阶测试](../go/internal/jobs/deep85_test.go)检查。

把 `len(body)` 改成只量正文。运行 `TestDeep85SizeAndClaim`，看差一字节时走错哪条路径。再读 `TestDeep85FailedDelivery`，解释为什么发送失败后第一次能取回，第二次就只剩状态。

[84 连续读三次，为什么第二次没有新输出](84-jobcursor.md) ← [全书目录](README.md) → [86 重启后能看到结果，为什么不能再停止它](86-jobreopen.md)
