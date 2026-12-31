# 177 明明完成了，为什么第二次读不到总价

## 同样得到 42，为什么有时查不到正文

让后台程序只做一件事，返回 42。等它完成再调用 `job_output`。一次实验得到正文，另一次只看到 `(no new output)`，两次的状态都是 `completed`。在调大等待时间以前，先找它第一次交付的地方。

在 `go` 目录运行

```sh
go run ./cmd/learn 177
go test -v ./_work -run '^Test177'
```

在 `_work/177_flowonce.go` 补全 `CollectReturn`。先读[用例](../go/learn/177_flowonce_test.go)，再对照[参考实现](../go/learn/177_flowonce.go)。

## 把通知也当成一次可能的读取

| 完成时发生的事 | 第一次主动读 | 第二次主动读 |
| --- | --- | --- |
| 通知已经带走结果 | 只有状态 | 只有状态 |
| 通知仅提醒完成 | 正文和状态 | 只有状态 |
| 通知未能送达 | 正文和状态 | 只有状态 |

小练习只展示两次主动读取的正文，空白格代表没有新增正文。进阶实现把任务的最终结果槽读出后清空。命令仍有自己的流式增量，不能为了支持工作流把旧的命令输出路径一起改掉。

对照[后台实验](../tests/sdk-workflow.mjs)。先等实际的完成通知到达，再查结果。然后把 `inlineOutputBytes` 设为零，这次通知只提醒。另有一个场景在结果出来前先进入等待，等待者会接收结果。三个场景都需要证据来确认先后，用固定延时做判断会把快机器和慢机器测成不同结论。

## 原版 DSH 把消费位置记在哪

先读 [`inlineCompletionNotice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L154-L161) 与 [`inline`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L379-L392)，核对通知何时可以带上结果。再读 [`readJob`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L486-L497)，找到标记已交付的位置。最后到 [`readBody`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L233-L239)，看新增正文与状态怎样组成一条面向模型的结果。

## 进阶实作　只领取一次最终正文

```sh
go run ./cmd/learn -deep 177
go test -overlay=./_deep177/overlay.json -v ./internal/jobs -run '^TestDeep177'
```

在 `_deep177/output.go` 重建 [`read`](../go/internal/jobs/output.go)，用[进阶测试](../go/internal/jobs/deep177_test.go)检查。

从 [Go 作业表](../go/internal/jobs/registry.go) 跟到[结果读取](../go/internal/jobs/output.go)，再对照 [TS 的作业实现](../ts/jobs.ts)。原版和课程都区分已结束与已交付。重启后可以读到过去的会话事件，已经结束的成员不会因此重跑。内存里的运行中任务仍不能靠一条历史记录自动接管。

回到[第 164 章](164-flowinput.md)再跑订单。现在你可以分别解释输入为什么得到接收、哪个孩子做了更正、父会话为何只得到一份总价，以及没有新增正文时该查哪里。

[176 把工作流交给后台，谁来收回它](176-flowjob.md) ← [全书目录](README.md) → [178 看两次进度，模型还能读到原文吗](178-watchoffset.md)
