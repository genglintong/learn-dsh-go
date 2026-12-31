# 86 重启后能看到结果，为什么不能再停止它

你重新打开项目。历史里写着后台命令已经返回 `price`，还能看到它的作业编号。此时模型若拿这个编号去停止作业，宿主应该做什么？先别猜进程是不是还活着。需要先确认当前服务是否真的拥有那个进程。

## 第一步　把退出点前移一条记录

| 最后一条记录 | 可以断言的事实 | 仍缺什么 |
| --- | --- | --- |
| `job/registered` | 有一次登记 | 尚无最终状态 |
| `job/settled` | 有结束记录 | 正文未必交付 |
| `agent/inbox/spliced` 插入通知 | 内容排入队列 | 可能被撤回或未写入历史 |
| 这条通知对应的 `user/message` | 正文已入账 | 仍然没有新进程的控制权 |

在 `go` 目录运行

```sh
go run ./cmd/learn 86
go test -v ./_work -run '^Test86'
```

在 `_work/86_jobreopen.go` 补全 `ReopenJobs`。先读[用例](../go/learn/86_jobreopen_test.go)，再对照[参考实现](../go/learn/86_jobreopen.go)。

`ReopenJobs` 的输入只包含作业相关的简化事件。先只看第一条，再每次多给一条。用通知编号去重，把已交付的正文放入 `history`。注意这个返回值描述的是已提交的历史。队列恢复、重试与写入中的失败要回到完整 SDK 检查，不能据此删除待投递记录。

## 第二步　让旧进程真的退出

在 `go` 目录运行

```sh
go test -count=1 -v ./cmd/dsh -run '^TestDeep86'
```

第一次进程由脚本模型请求 `bash`，命令是 `printf price`。模型从工具结果里取回动态编号，再请求 `job_output`。第二次进程使用同一个临时目录，先 `session/resume`，再 `job_list`，预期为空。最后拿旧编号调用 `job_kill`，预期得到 `unknown job`。如果测试只重建会话结构、仍共享原登记表，就无法复现这种边界。

另一个[三方实验](../tests/sdk-jobs.mjs)先确认正文通知已送达，然后让原版、Go、TypeScript 两两互开。检查下一个模型请求中正文恰好出现一次，同时新进程的登记表为空。这里还要区分同进程的越权，另一个会话碰到实际存在的作业应收到 `JOB_FOREIGN_SESSION`。

## 第三步　原版 DSH 为什么把两种状态分开

在 [`recordSessionEvent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L460-L480) 查看登记和结算写下的字段，去 [`user/message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L270-L285) 看工具什么时候承认通知送到。接着查看服务构造时的 [`store`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L167-L177)，最后沿 [`expect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L413-L432) 检查旧编号。生命周期记录能帮助解释发生过什么，当前的控制资格由当前服务中实际登记的句柄决定。

对照 [Go 的会话恢复](../go/cmd/dsh/sdk_recover.go)和[注册表](../go/internal/jobs/registry.go)，再看 [TS 会话恢复](../ts/sdk-recover.ts)和[进程服务](../ts/jobs.ts)。磁盘上的记录不会自己变成 `exec.Cmd` 或 `ChildProcess`。原版的作业服务还能接入其他生产者，这里验证的是本地 shell 与正常关机重开。宿主被强制杀死时遗留进程的操作系统级治理需要单独实验。

## 进阶实作　拆开历史消息与控制权

```sh
go run ./cmd/learn -deep 86
go test -overlay=./_deep86/overlay.json -v ./cmd/dsh -run '^TestDeep86'
```

在 `_deep86/sdk_jobs.go` 重建 [`runCommand`](../go/cmd/dsh/sdk_jobs.go)，用[进阶测试](../go/cmd/dsh/deep86_test.go)检查。

故意让新进程只根据 `job/registered` 在列表里生成一行，第二次启动的断言就会失败。修复时让每次新建宿主都从空控制表开始。要支持跨进程接管，需要另一个继续存活并验证所有权的服务，这已经超出日志重放的职责。

[85 任务完成了，该由谁告诉模型](85-jobnotice.md) ← [全书目录](README.md) → [87 工具到期，谁来报告超时](87-toolclock.md)
