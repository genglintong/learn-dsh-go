# 158 两个读取同时出发，哪个先交付

## 数量已经返回，能不能先给程序

程序要算总价，两个文件互不依赖，可以同时去读。回到第 152 章的 `Promise.all`。里面的两个读取按单价、数量的顺序发出。如果数量只有一行而单价在慢设备上，数量可能先到。结果保存在什么地方，什么时候才能交给下一层？

在 `go` 目录运行

```sh
go run ./cmd/learn 158
go test -v ./_work -run '^Test158'
```

在 `_work/158_ptcready.go` 补全 `ReadyPrefix`。先读[用例](../go/learn/158_ptcready_test.go)，再对照[参考实现](../go/learn/158_ptcready.go)。

## 画一张两列的等待表

左栏按发起顺序写编号，右栏写是否就绪。把第二行改成已完成，调用 `ReadyPrefix`。得到空列表时，请确认数量那份结果还在。再把第一行改成已完成，一次得到单价和数量两项。反过来只把第一行设成已完成，第一项可以先交，第二项继续等待。

这个做法会让已经完成的后续任务等待队首。换来的好处是日志、审批后的替换和程序看到的交付顺序一致。若按完成时间把两个数字附加到同一个切片，做乘法时往往看不出颠倒。把运算换成 `单价 - 数量`，7 和 6 对调立刻会从 1 变成负数。

继续给两次读之间插入一次修改文件的动作。独占工具必须等前面所有在途的读取退出。后面的读取也不能绕过这个修改动作，否则它会拿到旧内容。

## 原版 DSH 让哪两个队列配合

看 [`exclusiveActive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L431-L447) 如何限制启动，再到 [`commitHead`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L410-L422) 看每次只移除一个已完成的队首。[`drainDispatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L461-L469) 在结束时还要等待日志工作。原版可以在一个程序内持续推进这些队列，课程按解释器交出的批次派发，每批完成后再唤醒程序，跨批次的时序可能有差别。

## 进阶实作　安排并行读取和独占动作

```sh
go run ./cmd/learn -deep 158
go test -overlay=./_deep158/overlay.json -v ./harness -run '^TestDeep158'
```

在 `_deep158/tool_batch.go` 重建 [`RunSubcalls`](../go/harness/tool_batch.go)，用[进阶测试](../go/harness/deep158_test.go)检查。

在 Go 中复用已有的 `executeToolBatch`。把执行前的门禁、开始事件和提交回调都接回去，特别检查被拒绝的第二项仍能正确结算。打开 [TS 的执行路径](../ts/ptc.ts)找同样的起点和结算点。最后重跑第 152 章的实验，找两个开始和两个结算编号。

[157 时间预算怎样决定可以调用几次](157-ptclimit.md) ← [全书目录](README.md) → [159 同一份读取结果，为什么有两种样子](159-ptcvalue.md)
