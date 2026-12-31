# 183 关掉服务之后，旧任务为什么还在列表里

## 为什么关闭后还看见一行任务

服务准备重载，界面由另一个组件持有。你已经终止了报价工作，也收到了它的最终状态。只要最后没有告诉界面“这条记录已经移出当前集合”，下次打开面板仍然会看到旧行。先跟着一个真实的失败走一遍。

在 `go` 目录运行

```sh
go run ./cmd/learn 183
go test -v ./_work -run '^Test183'
```

在 `_work/183_watchremove.go` 补全 `ForgetJob`。先读[用例](../go/learn/183_watchremove_test.go)，再对照[参考实现](../go/learn/183_watchremove.go)。

## 先停止，再等，最后移除

| 次序 | 事件 | 这一刻可以做什么 |
| --- | --- | --- |
| 1 | `registered` | 在列表里显示正在运行 |
| 2 | `stopping` | 表示已发出取消请求，暂时保留这一行 |
| 3 | `settled` | 记录终态和原因，不再接受新输出 |
| 4 | `output` | 即使没有新增字节也允许查看者最后回读 |
| 5 | `removed` | 从当前集合里消失 |

最初我们只走到第四步。把最后一行补在错误位置也不行。如果先通知再删除，回调立即重查时仍会读到旧值。先阻止新工作进入，等已经在跑的任务结算，再移除索引，最后通知外部。历史会话的日志依旧留在它原来的存储里。

## 原版 DSH 什么时候释放观察关系

分别跟一次主动 [`remove`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L355-L359) 和整套服务退出时的 [`disposeAll`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L691-L701)。它们最后都要经过 [`drop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L679-L685)。手动移除遇到 `stopping` 需要拒绝，退出流程则负责取消和等待，不能留下悬而未决的孩子。

## 进阶实作　从作业表移除终态任务

```sh
go run ./cmd/learn -deep 183
go test -overlay=./_deep183/overlay.json -v ./internal/jobs -run '^TestDeep183'
```

在 `_deep183/observer.go` 重建 [`Remove`](../go/internal/jobs/observer.go)，用[进阶测试](../go/internal/jobs/deep183_test.go)检查。

[Go 退出实验](../go/internal/jobs/observer_test.go)读同一份五步预期，[TS 作业服务](../ts/jobs.ts)和[原版组件驱动](../tests/jobs-observer-original.mjs)运行相同的合成任务。在 `go` 目录试 `go test -v ./internal/jobs -run '^TestObserverShutdown$'`。成功条件包括列表为空和只出现一次移除通知。之后回看[第 178 章](178-watchoffset.md)，把“看过、领过、结束、移出列表”四件事分别解释给同伴听。

[182 关掉一个窗口，另一个为什么也停了](182-watchevent.md) ← [全书目录](README.md) → [184 写下单价前先给这份数据定规矩](184-storename.md)
