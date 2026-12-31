# 175 结果都交了，同一轮还能再写文件吗

## 一次返回里排了三个动作

子会话打算先写 `early.txt`，接着提交价格，再写 `late.txt`。三个动作已经出现在同一次模型返回里。仅仅告诉主循环“不必再请求模型”能阻止最后一次写入吗？不能。最后的文件操作已经在当前批次排队。

在 `go` 目录运行

```sh
go run ./cmd/learn 175
go test -v ./_work -run '^Test175'
```

在 `_work/175_flowguard.go` 补全 `AllowedEffects`。先读[用例](../go/learn/175_flowguard_test.go)，再对照[参考实现](../go/learn/175_flowguard.go)。

## 让副作用自己作证

1. 小函数用 `recorded` 表示提交已经通过校验。截取到这个标记为止，要把标记本身保留下来。提交之前的动作已经合法发生。
2. 把标记换成 `invalid`。校验失败还允许当前子会话更正，不能只看到工具名字就关门。
3. 在真实实现里，等到准备执行每一个工具时再问一次，记录是否已经生效，或者是否正在等外层程序做最后判定。前一章的 7 还在暂存时，后续写入就应该被拦住。
4. 对照[文件实验](../tests/sdk-workflow.mjs)的 `bridge blocks further writes`。先确认 `early.txt` 真有内容，再确认 `late.txt` 不存在。如果两个都没有，很可能是测试根本没装写文件工具，不能算通过。

## 原版 DSH 怎样守住当前批次

[`guard`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L117-L125) 在执行前检查状态，[`pending`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L132-L147) 说明什么情况下仍要暂时挡住后续行为。再看 [`acceptsInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L146-L158)，外部新消息是否可以进来也有自己的规则。这里先验证同一批次的工具，异步外部输入与提交正好相遇时还需要独立的并发实验。

## 进阶实作　停止提交之后的副作用

```sh
go run ./cmd/learn -deep 175
go test -overlay=./_deep175/overlay.json -v ./cmd/dsh -run '^TestDeep175'
```

在 `_deep175/sdk_workflow.go` 重建 [`structuredGate`](../go/cmd/dsh/sdk_workflow.go)，用[进阶测试](../go/cmd/dsh/deep175_test.go)检查。

从 [Go 的 structuredGate](../go/cmd/dsh/sdk_workflow.go) 跟到[内层派发](../go/cmd/dsh/sdk_ptc.go)。[TS 的 untilCapture](../ts/ptc.ts) 同样保留原有权限检查。去掉一个检查重跑对应分支，观察直接写入和程序内部写入可能只坏一边。最后恢复它，确认失败的外层调用仍能重试。

[174 先报七再报九，哪一次可以写入结果](174-flowcommit.md) ← [全书目录](README.md) → [176 把工作流交给后台，谁来收回它](176-flowjob.md)
