# 170 第二件商品先到了，谁能继续下一步

## 做一个整批等待一定会卡住的实验

单价和数量都在等回复。假设单价要等库存复核，库存却已经查完，可以立刻进入复核。如果宿主要求第一阶段的所有任务都完成才开始第二阶段，谁也等不到对方。这个例子用一条明确的依赖制造故障，和机器快慢无关。

在 `go` 目录运行

```sh
go run ./cmd/learn 170
go test -v ./_work -run '^Test170'
```

在 `_work/170_flowlane.go` 补全 `AdvanceLane`。先读[用例](../go/learn/170_flowlane_test.go)，再对照[参考实现](../go/learn/170_flowlane.go)。

## 跟着一次消息往返走

1. 输入位置 0 和 1 先各发出一个请求。小练习的 `[0,0]` 记录每个位置已经走完几步。位置 1 先返回，得到 `[0,1]`。
2. 让位置 1 进入第二步。它完成复核并通知位置 0，状态暂时变成 `[0,2]`。如果这里只有一把等待整批完成的锁，就根本发不出通知。
3. 将结果写回原位置。完成顺序影响进度，最后的数组仍按输入顺序排列。试把下标 1 误当成“第一个完成”，单价和数量很可能交换。乘法交换位置不影响总价，所以进阶测试直接比较数组。

在 `go` 目录运行持续等待的版本。打开[流水线测试](../go/internal/workflow/engine_test.go)，第一项等待 `ready` 通道关闭，第二项的第二步才会关它。前三位成员启动的间隙中，应先看到成员 2 的完成。

```sh
go test -count=1 -v ./internal/workflow -run '^TestWorkflowPipeline$'
```

## 原版 DSH 怎样安排等待

[`parallel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L283-L306) 接收一组可以执行的函数。[`pipeline`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L309-L328) 为每件商品各自推进一个阶段循环，每步能读到前一步的结果、原始商品和位置。普通单项抛错会留一个空位置。违反引擎约束需要让调用者知道。再读 [`childResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/host.ts#L244-L259) 与 [`controller.abort`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/host.ts#L325-L336)，看一次答复怎样返回，以及整次运行退出时还要等哪些工作结束。

## 进阶实作　从虚拟机取出一轮就绪结果

```sh
go run ./cmd/learn -deep 170
go test -overlay=./_deep170/overlay.json -v ./internal/workflow -run '^TestDeep170'
```

在 `_deep170/engine.go` 重建 [`advance`](../go/internal/workflow/engine.go)，用[进阶测试](../go/internal/workflow/deep170_test.go)检查。

在 [Go 引擎](../go/internal/workflow/engine.go) 里，传给 `advance` 的空指针表示启动，之后一次只回填一个答复。同步执行计时器在函数返回时停止，等待模型由外层上下文负责。对照 [TS 的工作线程](../ts/workflow-worker.ts) 和 [调度循环](../ts/workflow.ts)，辨认出负责等待与负责计算的两端。

[169 拒绝一次请求，会用掉最后的名额吗](169-flowquota.md) ← [全书目录](README.md) → [171 要求交回单价，却没定义单价是什么](171-flowshape.md)
