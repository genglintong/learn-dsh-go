# 163 会话恢复时为何不再跑一次程序

## 程序结束，进程也退出了

现在回到两份小文件。请把第 152 章实验里 `total`、`total:ptc:1`、`total:ptc:2` 分别写到纸上，给每个编号留出启动和结果两格。再想象程序退出后，用户打开同一会话。若把六条记录都变成模型消息，哪两条结果没有对应的模型请求？

在 `go` 目录运行

```sh
go run ./cmd/learn 163
go test -v ./_work -run '^Test163'
```

在 `_work/163_ptcreplay.go` 补全 `ProgramHistory`。先读[用例](../go/learn/163_ptcreplay_test.go)，再对照[参考实现](../go/learn/163_ptcreplay.go)。

## 从日志生成历史，避免再次执行

1. 读到外层 `tool/call`，把 `total` 放入待配对集合。模型只申请了这一个动作。
2. 读到 `tool/ptc-dispatch-start` 和 `tool/ptc-dispatch`，可以画出两次读取的时间线。两条子结果都属于程序内部，不能冒充外层的 `tool/result`。只有启动记录时，更不能假定文件一定读到了。
3. 找到同编号的外层结果，先检查调用归属和内容，再把 42 交给模型并移除待配对项。小函数忽略重复项，完整恢复器对损坏的记录另有检查。无论如何都不该重跑产生结果的代码。想象那次操作是写订单，重跑一次会发生什么？

## 原版 DSH 给了哪些可验证的证据

从 [`parentCallId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L559-L566) 和 [`rootCallId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L533-L545) 看原版如何留下两层关系，从 [`runController`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L697-L710) 看外层结束前还有哪些排空工作。要判断重启后的行为，再看[跨端实验](../tests/sdk-ptc.mjs)中的 `hands a truncated V4 subcall`。它让一个实现先写档并关停，再让另一个实现原地恢复。三种写端乘三种读端，一共九种组合。

实验把上限设为 48，读到 7 后打印 80 次。第一块只有 44 个 7，第二块是截断说明。只接受一个文字块的恢复器会在这里失败。恢复后单独检查 `typeof unit` 是 `undefined`，并数清没有新增任何子调用。变量在进程内，工具历史在日志中，两者的寿命到此分开。

## 进阶实作　验证结果对应的调用与内容块

```sh
go run ./cmd/learn -deep 163
go test -overlay=./_deep163/overlay.json -v ./cmd/dsh -run '^TestDeep163'
```

在 `_deep163/sdk_tools.go` 重建 [`readSDKToolResult`](../go/cmd/dsh/sdk_tools.go)，用[进阶测试](../go/cmd/dsh/deep163_test.go)检查。

先从 [Go 的恢复分支](../go/cmd/dsh/sdk_recover.go)和 [TS 的恢复分支](../ts/sdk-recover.ts)找到被跳过的子记录。回到 `readSDKToolResult` 和 [TS 的结果校验](../ts/sdk-tools.ts)，保留对错误、附件和调用编号的核对。最后再跑一次 `go test -count=1 -v ./cmd/dsh -run '^TestProgramBoundary$'`，给每条输出标上它的消费者。

[162 一次死循环会留下怎样的环境](162-ptcstop.md) ← [全书目录](README.md) → [164 模型开出一张工作单，谁来核对输入](164-flowinput.md)
