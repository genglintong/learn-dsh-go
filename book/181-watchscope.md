# 181 订了甲的进度，能看到乙的任务吗

## 知道一个作业编号代表什么

甲在核价，乙在整理库存。两个会话使用同一张进程内作业表。乙能看见自己启动的作业，但不应该因为同样订阅了进度就知道甲在做什么。再加一条由宿主启动、没有绑定具体会话的共享任务。此时只按名字完全相同过滤，又会把共享任务挡在外面。

在 `go` 目录运行

```sh
go run ./cmd/learn 181
go test -v ./_work -run '^Test181'
```

在 `_work/181_watchscope.go` 补全 `WatchVisible`。先读[用例](../go/learn/181_watchscope_test.go)，再对照[参考实现](../go/learn/181_watchscope.go)。

## 先算应当交给谁，再保护读取入口

1. 把监听者记作 A。依次发出所有者为 A、B 和无主的三条通知。普通视图应只得到第一条和第三条。改变输入，检验没有填写监听者也不能随意接收 A 的作业。
2. 打开明确的全局选项。宿主现在能观察三条通知。这里的信任边界是把订阅接口交给哪个宿主，课程没有把这个标志作为模型参数。
3. 再构造一个组合。比如报价员属于 `work` 和 `read` 两层，另一个组合叫 `elsewhere`。前两者可接收，后者不可以。这个范围取决于提供服务时挂载的上下文。
4. 直接拿甲的编号，以乙身份主动读取。即使之前都没有发错通知，读取仍应返回 `JOB_FOREIGN_SESSION`。订阅过滤替代不了请求的访问检查。

## 原版 DSH 如何划分范围

先在 [`JobEventFilter`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs/src/types.ts#L289-L300) 看选项，再沿 [`emit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/events.ts#L81-L92) 看事件总线怎样先处理普通订阅、再沿作用域逐层分发。[`assertAccess`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/jobs-local/src/index.ts#L417-L430) 由读取入口调用，和通知分发互相独立。

## 进阶实作　判定一条作业事件该交给谁

```sh
go run ./cmd/learn -deep 181
go test -overlay=./_deep181/overlay.json -v ./internal/jobs -run '^TestDeep181'
```

在 `_deep181/events.go` 重建 [`matches`](../go/internal/jobs/events.go)，用[进阶测试](../go/internal/jobs/deep181_test.go)检查。

在 [Go 的 Filter](../go/internal/jobs/events.go) 和 [TS 的 Observers](../ts/jobs-observer.ts) 中，课程由宿主显式传入作用域列表，原版从 Cordis 的上下文树解析。对照[真实命令实验](../go/internal/jobs/observer_process_test.go)中的 `lesson` 与 `elsewhere` 两个监听。列表、主动读取和订阅在这组测试中分别受检。

[180 进程已经退出，为什么不能立刻缩小缓冲](180-watchbudget.md) ← [全书目录](README.md) → [182 关掉一个窗口，另一个为什么也停了](182-watchevent.md)
