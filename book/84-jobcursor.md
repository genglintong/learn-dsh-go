# 84 连续读三次，为什么第二次没有新输出

现在让价格命令先写标准输出 `price`，停住，随后写 `end` 和一条标准错误 `fee`，最后带着退出码 3 结束。模型一共读三次。要是每次都把内存里的全部内容交出去，它会看到三次 `price`。这可能让它误以为发生了三笔交易。

## 第一步　先把写入量和已读量分开

纸上画三列，每次调用只改变它真正负责的列。这个小模型用“块数”作位置，便于先把逻辑看清。

| 动作 | 已有块数 | 已读位置 | 交付 |
| --- | --- | --- | --- |
| 写入 price | 1 | 0 | 尚未读取 |
| 第一次读 | 1 | 1 | price，运行中 |
| 再列一次作业，随后读 | 1 | 1 | 没有新输出，运行中 |
| 写入 fee 和 end，退出后读 | 3 | 3 | end，错误通道的 fee，退出码 3 |

在 `go` 目录运行

```sh
go run ./cmd/learn 84
go test -v ./_work -run '^Test84'
```

在 `_work/84_jobcursor.go` 补全 `ReadDelta`。先读[用例](../go/learn/84_jobcursor_test.go)，再对照[参考实现](../go/learn/84_jobcursor.go)。

把 `after` 当成第一次还没有交付的位置。只扫描 `pieces[after:]`，按通道拼起来。正文末尾有换行时直接追加状态行，防止多一个空行。没有任何新字节时仍要返回当前状态。下一次位置总是这次看到的总量。

## 第二步　等待提前返回，检查进程还在不在

在仓库根目录运行下列测试。把模式切到“用户插话”，比较同一条等待调用收到的状态。

```sh
node --test --test-name-pattern='SDK jobs Go releases a waiting' tests/contract.mjs
```

测试启动一条等待文件的命令，调用 `job_output` 并要求等待，再用 `/plan` 发送下一步用户输入。返回行包含 `running, user steered`。这时事件里只有登记。放行文件出现后才有结束记录和结果通知。若把等待上下文直接传给后台进程，用户一句话就会误杀工作。

## 第三步　对照原版 DSH 的三种观察者

读 [`job_list`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L549-L566)，它能列出状态，不能推进模型读取位置。读 [`readJob`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L486-L497)，看游标和可交付一次的最终结果。再读 [`readBody`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L232-L239)，输出增量和结果先合并，渲染时才加状态。[`user steered`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src/index.ts#L485-L503) 连接的是当前步骤的用户输入，普通作业通知不应中断其他等待。

[Go 的 Registry.Read](../go/internal/jobs/registry.go)释放互斥锁后再等，醒来重拿锁，然后消费增量。[TS 的 Job.wait 和 Jobs.control](../ts/jobs.ts)在本次等待结束时注销监听。课程 SDK 目前只向模型开放消费式读取，读过的内存块可以释放。原版还有供其他观察者按位置读取的接口，终态有单独的保留量。

## 进阶实作　交付增量并推进读取位置

```sh
go run ./cmd/learn -deep 84
go test -overlay=./_deep84/overlay.json -v ./internal/jobs -run '^TestDeep84'
```

在 `_deep84/output.go` 重建 [`take`](../go/internal/jobs/output.go)，用[进阶测试](../go/internal/jobs/deep84_test.go)检查。

把 `delta.take` 最后的清空操作删去，先观察第二次读重复输出。再试着把累计字节数也置零，第 85 章决定能否直接发送结果时就会低估原来产生过多少内容。

[83 只剩八个字节，哪些输出真的丢了](83-jobtail.md) ← [全书目录](README.md) → [85 任务完成了，该由谁告诉模型](85-jobnotice.md)
