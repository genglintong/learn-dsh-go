# 176 把工作流交给后台，谁来收回它

## 交给后台以后，谁对这次计算负责

回到订单。报价服务有点慢，父会话希望先做别的事。它请求 `run_in_background` 后，本轮工具会先结束，后面还有人在算总价。如果让工作流继续使用本轮请求的上下文，本轮一结束，报价员也会被连带取消。反过来，随手使用一个永不取消的上下文，又会让关闭宿主时留下后台工作。

在 `go` 目录运行

```sh
go run ./cmd/learn 176
go test -v ./_work -run '^Test176'
```

在 `_work/176_flowjob.go` 补全 `ClaimJob`。先读[用例](../go/learn/176_flowjob_test.go)，再对照[参考实现](../go/learn/176_flowjob.go)。

## 沿用已经存在的作业表

回看[第 81 章](81-jobslot.md)。现在需要把运行脚本也当成一种能产生结果的作业。先把并发上限设为一，假设 A 的后台命令还在执行。

1. 在小练习里登记活跃所有者 `[A]`。A 再申请工作流应被拒绝，B 的申请不受这条命令影响。删去已经完成的命令，A 才能登记下一条。
2. 真实入口先在同一把锁下检查状态、控制器与名额。检查失败时，连 `Open` 都不能执行，否则前台会看到一份根本不存在的工作。
3. 从宿主生命周期派生作业上下文，由作业表保管取消函数。获准后登记作业，把计算交给执行器。停止作业时先取消，等子任务都已退出才交付最终状态。

## 原版 DSH 怎样接手

沿 [`startBackgroundRun`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L265-L285) 找到所有者和工具调用的关系。第二步跟到作业表的 [`JOB_LIMIT_REACHED`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L228-L242)。第三步看原版怎样等待 [`dispose`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L290-L309) 完成，避免工作流已经宣布结束却还有成员提交记录。程序内的后台作业还有两个调用编号，内层说明是谁创建，根编号说明属于哪次外层执行。

## 进阶实作　登记后台工作并传递取消

```sh
go run ./cmd/learn -deep 176
go test -overlay=./_deep176/overlay.json -v ./internal/jobs -run '^TestDeep176'
```

在 `_deep176/task.go` 重建 [`Start`](../go/internal/jobs/task.go)，用[进阶测试](../go/internal/jobs/deep176_test.go)检查。

读 [Go 的 Task](../go/internal/jobs/task.go) 与 [TS 的 Jobs.start](../ts/jobs.ts)。前者用函数连接工作流和作业表，后者用承诺等待收尾。进阶用例让真实任务阻塞在取消信号上，先用另一个会话尝试停止它，再由拥有它的会话停止。对照 [Go 的 scheduleWorkflow](../go/cmd/dsh/sdk_workflow.go)，确认取消作用于这条作业。

[175 结果都交了，同一轮还能再写文件吗](175-flowguard.md) ← [全书目录](README.md) → [177 明明完成了，为什么第二次读不到总价](177-flowonce.md)
