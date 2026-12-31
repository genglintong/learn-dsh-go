# 82 超时后再执行一遍，会多写一笔吗

定时器响了，界面还没有拿到结果。你写下了一个容易想到的补救办法，先杀掉前台命令，再用相同参数到后台重试。假如命令做的是 `printf x >> count`，而它已经写完、正在等下一份输入，重试后文件会有几个 `x`？

## 第一步　把重复执行变成看得见的现象

在 `go` 目录运行参考测试。它在临时目录里做三件事，追加一个字符，等待 `proceed` 文件，再打印 `end`。

```sh
go test -count=1 -v ./internal/jobs -run '^TestDeep82Once$'
```

前台等 80 毫秒，得到一个作业编号。测试随后才创建 `proceed`。最后校验三个互相独立的证据，读到 `end`，计数文件恰好一个字符，生命周期事件只有一次登记和一次结束。单看最终的 `end` 会漏掉重复写入。

在 `go` 目录运行

```sh
go run ./cmd/learn 82
go test -v ./_work -run '^Test82'
```

在 `_work/82_handoff.go` 补全 `CommandEnd`。先读[用例](../go/learn/82_handoff_test.go)，再对照[参考实现](../go/learn/82_handoff.go)。

## 第二步　画出哪一个等待结束了

| 观察到的事 | 此刻进程 | 接下来做什么 |
| --- | --- | --- |
| 定时器和退出同时到达 | 已经结束 | 收取最终结果 |
| 前台到期 | 还在运行，有预登记 | 移交同一个编号 |
| 前台到期 | 还在运行，无预登记 | 停止并等待退出 |
| 调用者撤销 | 还在运行 | 清理进程，报告已撤销 |

在 `CommandEnd` 里先检查当前状态。把 `cancel` 分支放到移交之前，再要求能移交的作业具有非空编号。若只检查“有编号”，取消动作也会变成后台运行。把 `timeout` 和 `cancel` 两个输入互换，试着从日志猜出哪一条进程本来应该消失。

## 第三步　原版 DSH 在哪里决定移交

从 [`waitOnJob`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src/index.ts#L340-L364) 起读，传入等待的是已经登记的对象。调用撤销后进入停止逻辑。接着看 [`timed out during preparation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src/index.ts#L365-L377)，准备期到点，真实进程可能还不存在。再看 [`promoted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src/index.ts#L383-L402)，真正移交会先消费已可见的增量，然后返回原编号。最后在 [`killJob`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L500-L509) 找到 `stopping`，请求停止和确认退出之间仍有时间差。

[Go 的 Run](../go/internal/jobs/registry.go)用 `select` 等待完成、取消和定时器。定时器获胜仍要加锁重读当前状态。移交分支把记录改为后台并返回，完成分支留给等待进程退出的协程收尾。[TS 的 launch 和 wait](../ts/jobs.ts)通过 Promise 让三种来源竞争同一次返回。Go 在同步启动成功后才设置这只前台计时器，未复刻原版异步准备阶段的独立截止路径。

## 进阶实作　让同一进程度过截止时间

```sh
go run ./cmd/learn -deep 82
go test -overlay=./_deep82/overlay.json -v ./internal/jobs -run '^TestDeep82'
```

在 `_deep82/registry.go` 重建 [`Run`](../go/internal/jobs/registry.go)，用[进阶测试](../go/internal/jobs/deep82_test.go)检查。

再跑 `TestDeep82CancelAndDeadline`。它等登记回调后撤销，随后关闭转后台策略重新做一次到期测试。不要为了通过用例放大时间。验证时特别检查，当前台返回以后，究竟由谁继续等待 `cmd.Wait`，谁负责记录退出和关闭管道。

[81 同一条命令，为什么有时能转后台](81-jobslot.md) ← [全书目录](README.md) → [83 只剩八个字节，哪些输出真的丢了](83-jobtail.md)
