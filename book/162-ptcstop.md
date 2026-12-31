# 162 一次死循环会留下怎样的环境

## 两种失败能不能用同一条清理逻辑

第 157 章的第三次读取被拒绝。程序已经有了价格，下一轮可以继续计算。现在把第三次读取换成不会主动停下来的循环。若宿主只在开始和结束查看取消信号，它将永远等不到结束。继续沿用一块刚被强行打断的内存也很危险，上一条指令可能只做完了一半。

在 `go` 目录运行

```sh
go run ./cmd/learn 162
go test -v ./_work -run '^Test162'
```

在 `_work/162_ptcstop.go` 补全 `KeepProgram`。先读[用例](../go/learn/162_ptcstop_test.go)，再对照[参考实现](../go/learn/162_ptcstop.go)。

## 先决定谁拥有解释器

1. 每次独立执行时，为一次调用分配环境，完成后释放。默认持久模式则把解释器归到当前拥有者。换一个会话，不能读到前一个会话的变量。
2. 可以正常返回的异常，由解释器把已经初始化的名字交出来。达到调用上限时，宿主仍在和解释器交换请求，可以走收尾过程，保留这些绑定。
3. 计算没有让出执行权时，让外面的时钟中止工作。课程 Go 端用上下文取消中断 WASM，TS 端可以终止工作线程。回收失效环境，再用新环境接收下一段程序。已经执行的文件操作不随堆一起撤销。

到[共享测试](../tests/sdk-ptc.mjs)中找 `interrupts an active loop`。它先运行一个正常程序，再对受控解释器里的循环给 150 毫秒，最后执行 `inspect("after")`。练习只运行已有测试，不要在主进程里直接运行死循环。这个断言检查下一次能工作，不能推断原版的堆和课程采用相同清理策略。

## 原版 DSH 怎么隔开两次运行

[`PtcCalls`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc-calls.ts#L21-L33) 按会话记录正在执行和重置的任务。[`run`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc-calls.ts#L54-L72) 要等前一次清理结束。[`reset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/index.ts#L144-L158) 由宿主明确释放环境并通知会话。再看 [`limitError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L714-L731) 如何把调用额度、外层取消和普通执行失败分开。课程目前提供关闭时回收和中断后重建，未提供全部主机重置界面。

## 进阶实作　限定环境的所有权与释放时机

```sh
go run ./cmd/learn -deep 162
go test -overlay=./_deep162/overlay.json -v ./internal/ptc -run '^TestDeep162'
```

在 `_deep162/owner.go` 重建 [`Run`](../go/internal/ptc/owner.go)，用[进阶测试](../go/internal/ptc/deep162_test.go)检查。

先接好 `context.AfterFunc`、停止回调和延迟清理，再写循环读取输出、处理子调用、回送结果。对照 [TS 的 ProgramOwner](../ts/ptc.ts)与[工作线程](../ts/ptc-worker.ts)。进阶用例给零次可用额度，检查宿主没有派发，变量还能读。主动关闭后再次读取才会得到 `undefined`。

[161 让文字和图片留在原来的位置](161-ptcimage.md) ← [全书目录](README.md) → [163 会话恢复时为何不再跑一次程序](163-ptcreplay.md)
