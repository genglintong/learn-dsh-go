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

## 第四步　主 Shell 已经退出，谁负责最后一个子进程

假设后台作业在整理当天的订单。Shell 启动一个工人进程。工人关闭输出管道，收到停止请求后需要 150 毫秒写完清理记录。主 Shell 却马上退出。你会在哪一行停止计时？

先在 `go` 目录只用 Go 做一次预测。打开 [TestGroupGrace](../go/internal/jobs/process_unix_test.go)，测试用虚拟时钟和信号函数代替真实系统进程。它把“进程组已经消失”和“刚刚发出了停止信号”分成了两件事。

```sh
go test -count=1 -v ./internal/jobs -run '^TestGroupGrace$'
```

| 让信号函数返回什么 | 你应当看到什么 | 如果做错了 |
| --- | --- | --- |
| `gone` 第一次探测就消失 | 立即结束观察 | 继续向同一个编号发信号有误伤风险 |
| `graceful` 在 100 毫秒的期限前离开 | 没有强停信号 | 一看到主进程退出就强停会打断清理 |
| `stubborn` 期限到了仍存活 | 只发一次强停信号 | 随主进程一起取消计时器会留下子进程 |
| `unobservable` 无权限确认进程组状态 | 课程停止发送信号 | 不能从一次探测错误推断已安全回收 |
| `zombie` 已强停但观察一直未结束 | 课程限制最后一次等候的长度 | 关闭 SDK 时可能卡住 |

沿 [Go 的 cancel](../go/internal/jobs/registry.go) 找 `r.terminate`，再进入 [finishGroup](../go/internal/jobs/process_unix.go)。POSIX 进程组是让一条命令和它的普通子进程一起接收信号的集合。新作业先建立自己的组。取消时给这个组发 `SIGTERM`，让程序有机会自行结束。向同一组发信号 0 只探测状态。若仍存活到截止点，才发 `SIGKILL`。

原版把 [`terminateWithReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/spawn.ts#L345-L376) 和 [`cleanup`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/spawn.ts#L417-L429) 分开。第一次确认进程组不在了，就停止升级信号。直接子进程先退出时，保留宽限期。Go 的 `Registry.groups` 和 [TS 的 ProcessGroups](../ts/jobs-groups.ts) 都放在作业表这一层，单个作业结算时不会提前清掉这个观察者。

现在从仓库根目录跑真实 macOS 实验。

```sh
npm run build
node --test --test-name-pattern='checks the process group after its leader exits' tests/contract.mjs
```

[实验](../tests/sdk-jobs.mjs)把宽限期设为 650 毫秒。`cleanup` 这一组要看到清理标记和子进程退出，`deadline` 这一组的子进程不处理停止请求，最后也要退出。修复前两端都能显示作业已停止，却都丢了第一组的标记。现在这两组在原版、Go 和 TS 上都通过。怎样加入原版，见[进程组对照](../docs/original-dsh.md#主进程退出之后的清理)。

## 进阶实作　让同一进程度过截止时间

```sh
go run ./cmd/learn -deep 82
go test -overlay=./_deep82/overlay.json -v ./internal/jobs -run '^TestDeep82'
```

在 `_deep82/registry.go` 重建 [`Run`](../go/internal/jobs/registry.go)，用[进阶测试](../go/internal/jobs/deep82_test.go)检查。

再跑 `TestDeep82CancelAndDeadline`。它等登记回调后撤销，随后关闭转后台策略重新做一次到期测试。不要为了通过用例放大时间。验证时特别检查，当前台返回以后，究竟由谁继续等待 `cmd.Wait`，谁负责记录退出和关闭管道。

[81 同一条命令，为什么有时能转后台](81-jobslot.md) ← [全书目录](README.md) → [83 只剩八个字节，哪些输出真的丢了](83-jobtail.md)
