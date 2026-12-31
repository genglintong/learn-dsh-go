# 81 同一条命令，为什么有时能转后台

上一章两个成员争同一张卡。现在 `price` 领到了任务，想让测试在后台跑，同时继续阅读价格代码。如果先启动测试，几秒后才发现后台没有可用名额，这个已经启动的进程该归谁管？

这里的作业是宿主正在管理的一次工作。任务卡记“谁负责查价”，作业表记“谁能读这个进程的输出、谁能让它停下”。一个任务可以跑好几条命令。先在纸上给两种编号各画一列。

## 第一步　复现一个看似矛盾的拒绝

用[独立命令配置](../examples/jobs.patch.yml)替换持久 shell。原来可以在一次调用里切目录、下次继续用。现在每条 `bash` 都有自己的进程，上一条 `cd sub` 不会改变下一条的起点。以下实验使用本地回环服务，命令只在临时项目执行。在仓库根目录构建后运行

```sh
npm run build
node --test --test-name-pattern='SDK jobs Go keeps owner admission' tests/contract.mjs
```

测试把每个会话的上限设为一。对 `desk` 发出 `sleep 10` 并要求后台运行，拿到编号后立即再发一条 `true`。同样的命令，要求后台运行得到 `JOB_LIMIT_REACHED`，改为前台却可以执行。切到 `other`，它的第一个名额仍然可用。最后停止前一条，等确认退出，再重试。

在 `go` 目录运行

```sh
go run ./cmd/learn 81
go test -v ./_work -run '^Test81'
```

在 `_work/81_jobslot.go` 补全 `ChooseJob`。先读[用例](../go/learn/81_jobslot_test.go)，再对照[参考实现](../go/learn/81_jobslot.go)。

## 第二步　手工列出四个状态

| desk 中已有记录 | 属于 desk | 占名额 | 为什么 |
| --- | --- | --- | --- |
| 正在运行 | 是 | 是 | 还在产生输出 |
| 请求停止 | 是 | 是 | 可能仍有子进程活着 |
| 正常结束 | 是 | 否 | 还能查结果，已经不占执行资源 |
| other 的运行记录 | 否 | 否 | 限制按所有者计算 |

先错一次。直接比较 `len(seats)` 和上限。跑测试，看看哪个会话被误伤。再改成只统计本会话的 `running` 和 `stopping`。最后才看 `background` 这个意图。普通前台允许转后台时可以预登记。名额已满，退回直接执行，到期必须收掉。显式要求后台时，缺少控制器和名额已满要分别报错。

## 第三步　对照原版 DSH 的调用顺序

从 [`startJob`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src/index.ts#L547-L574) 的两个调用点出发。显式后台立即拿编号。普通调用在尝试登记时有处理失败的分支。到登记服务内看 [`JOB_CONTROLLER_UNAVAILABLE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L217-L241) 和 [`activeJobCount`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L404-L411)。注册表存在只能说明进程有地方登记，当前会话还需要能读取与停止作业的控制器。

在 [Go 注册入口](../go/internal/jobs/registry.go)找 `register`。它持锁调用 `admit`，决定之后才 `cmd.Start`。若把计数和放入表分成两段锁，两个调用可能同时拿到最后一个位置。对读 [TS 的 Jobs.launch](../ts/jobs.ts)，在首次异步等待前先把记录放进表里。两个实现都把准备好的工作留给同一个所有者。

## 进阶实作　在启动之前核对名额

```sh
go run ./cmd/learn -deep 81
go test -overlay=./_deep81/overlay.json -v ./internal/jobs -run '^TestDeep81'
```

在 `_deep81/registry.go` 重建 [`admit`](../go/internal/jobs/registry.go)，用[进阶测试](../go/internal/jobs/deep81_test.go)检查。

把已有状态改成 `stopping`，再改成 `completed`，预言第二次报名能否成功。进一步去掉 `tool-jobs`，保留作业登记服务。三端在这个配置中仍公布后台参数，真正要求后台才返回控制器不可用。课程的进程服务只接管显式装入的本地命令，未模拟原版任意插件提供的生产者。

[80 两个孩子抢一张卡，锁到底放在哪里](80-shared.md) ← [全书目录](README.md) → [82 超时后再执行一遍，会多写一笔吗](82-handoff.md)
