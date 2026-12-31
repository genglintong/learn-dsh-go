# 174 先报七再报九，哪一次可以写入结果

## 先报 7，程序失败，再报 9

前面的报价员直接调用 `structured_output`。把他切到[第 152 章](152-ptcroot.md)的程序模式。代码先执行 `await tools.structured_output({price:7})`，然后发生异常。这时子工具已经返回成功，外层 `run_code` 整体却失败了。如果读取到第一个成功就把 7 写进报告，稍后的合法修正 9 永远送不到父会话。

在 `go` 目录运行

```sh
go run ./cmd/learn 174
go test -v ./_work -run '^Test174'
```

在 `_work/174_flowcommit.go` 补全 `AcceptReport`。先读[用例](../go/learn/174_flowcommit_test.go)，再对照[参考实现](../go/learn/174_flowcommit.go)。

## 沿同一条执行链观察三处状态

| 时刻 | 当前候选 | 已经可以交给父会话的值 |
| --- | --- | --- |
| 第一次内部校验成功 | 7 | 空 |
| 第一次外层执行失败 | 空 | 空 |
| 第二次内部校验成功 | 9 | 空 |
| 第二次外层执行成功 | 空 | 9 |

练习用字符串模拟整张报告，空串表示尚未保存。先让第一次失败，再让两次都成功。第一次失败不能留下值，第一次已经成功也不允许下一次覆盖。真实工具还要验证这份对象，例如整数不能用字符串顶替。

## 原版 DSH 的最后判定在哪

[`staged`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L66-L76) 按本次调用保留候选，[`concludeTurn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L97-L109) 提出结束当前回合的请求。直接调用等最终结果通知，嵌套调用还要靠 [`pending`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L129-L148) 记住外层执行身份，直到外层也成功。沿另一条边界读 [`recordsRun`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L445-L454)。若调用工作流的外面已经有一层程序，原版用程序的子调用事件表示这次操作。

## 进阶实作　提交前等待外层确认

```sh
go run ./cmd/learn -deep 174
go test -overlay=./_deep174/overlay.json -v ./cmd/dsh -run '^TestDeep174'
```

在 `_deep174/sdk_workflow.go` 重建 [`captureStructured`](../go/cmd/dsh/sdk_workflow.go)，用[进阶测试](../go/cmd/dsh/deep174_test.go)检查。

对照 [Go 的 Scope](../go/internal/ptc/owner.go)、[结果写入](../go/cmd/dsh/sdk_session.go)与 [TS 的执行对象](../ts/ptc.ts)。`Scope` 每次调用重建。即使程序变量可以跨轮保留，上次的待提交对象也不能留在解释器里。再看 [三方嵌套测试](../tests/sdk-workflow.mjs)中 `bridge stages typed output` 的两条路，比较模型请求次数。在程序里还可以对 `result` 做加一运算，显示用的字符串另走一个字段。

[173 换一个模型询价，会影响下一位同事吗](173-flowroute.md) ← [全书目录](README.md) → [175 结果都交了，同一轮还能再写文件吗](175-flowguard.md)
