# 157 时间预算怎样决定可以调用几次

## 这段程序只读三次，为什么第三次没有出发

大循环可以一直请求工具。只限制运行秒数会遇到一个问题，快工具在短时间内就可以占满队列。上一章给每个请求排了号，本章用这个编号决定是否还让它出发。

打开[三端共享实验](../tests/sdk-ptc.mjs)，搜索 `priceBeforeLimit`。实验使用默认 120 秒，每分钟只给一次。程序先记下单价，再顺序读三次。预期是两对读文件事件，外层 `CODE_RUN_FAILED`，程序末尾的 `past` 没有打印。下一次单独读取变量仍然能拿到 7。

在 `go` 目录运行

```sh
go run ./cmd/learn 157
go test -v ./_work -run '^Test157'
```

在 `_work/157_ptclimit.go` 补全 `CallAllowance`。先读[用例](../go/learn/157_ptclimit_test.go)，再对照[参考实现](../go/learn/157_ptclimit.go)。

## 在纸上模拟三次尝试

1. 先算出这次实际可用多少毫秒。部署上限是 60000，默认是 120000，调用者省略了参数。取较小值后得到 60000。我们曾经把这种配置当作启动错误，拿同一份配置对照原版后修复了两种实现。
2. 换成每分钟两次。给 30000 毫秒恰好够一次，29000 毫秒只有约 0.97 次，向下取整得到零。预算约束的是这次程序最多能发起几次调用，等待下一分钟不会在程序中自动补满。
3. 程序把文件名写错了。该次尝试已经占用额度，修好文件名再试要扣第二次。失败不计数会让一个短小的重试循环占满执行器。

## 原版 DSH 从哪拿预算

原版运行时在 [`defaultMs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/index.ts#L95-L97) 收紧默认时长，[`controlParameters`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L110-L120) 用这个值生成模型能读到的说明。运行时解析完本次请求后，[`maxSubCalls`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L690-L698) 才有准确的分母和时长。沿着 [`ToolCallLimitExceededError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L484-L491) 看取消和参数规范化的先后顺序。触顶的那一次还没走到工具。

## 进阶实作　从生效时长推导调用额度

```sh
go run ./cmd/learn -deep 157
go test -overlay=./_deep157/overlay.json -v ./internal/ptc -run '^TestDeep157'
```

在 `_deep157/owner.go` 重建 [`allowance`](../go/internal/ptc/owner.go)，用[进阶测试](../go/internal/ptc/deep157_test.go)检查。

Go 的 `allowance` 需要处理带小数的输入和部署上限。对照 [TS 的预算计算](../ts/ptc.ts)，让上限低于默认，再把请求写得很长。检查说明和执行是否继续使用同一个上限。第 162 章会回到这个错误，解释为什么额度耗尽后还能读到变量。

[156 调用交出去后还能改掉参数吗](156-ptcfreeze.md) ← [全书目录](README.md) → [158 两个读取同时出发，哪个先交付](158-ptcready.md)
