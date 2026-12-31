# 140 两条命令交错时谁先拿到结果

## 用同一个名字发两次请求

第一次 `/goal` 还没有处理完，第二次也到了。把监控界面的四条事件摊开。编号这里简写为 `a` 和 `b`。

| 位置 | 事件 | 编号 | 读者应记住什么 |
| --- | --- | --- | --- |
| 1 | `run` | a | a 已开始 |
| 2 | `run` | b | 两次都在途 |
| 3 | `done` | b | 只能完成 b |
| 4 | `done` | a | 现在才能完成 a |

在 `go` 目录运行

```sh
go run ./cmd/learn 140
go test -v ./_work -run '^Test140'
```

在 `_work/140_cmdpair.go` 补全 `PairCommand`。先读[用例](../go/learn/140_cmdpair_test.go)，再对照[参考实现](../go/learn/140_cmdpair.go)。

## 故意读错一次

只读前三行，写一个函数直接返回遇到的第一条完成记录。请求 a 会得到 b 的结果。即使你再加一层命令名比较，两条命令的名字仍然相同。

修复只用一个布尔量。先跳过不属于目标编号的事件。看到自己的启动记录才置为运行中。随后遇到自己的完成事件才取结果。如果日志恰好停在第三行，要返回 `false`。读者若同时跟踪多个调用，可把这个布尔量扩展为以编号为键的表。

## 原版 DSH 为什么先写启动

[`mintCommandId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L445-L451) 组合实例标识和调用计数器。新进程即使从 1 开始，也不应接管上次进程的第 1 条命令。读 [`execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L361-L382) 观察写启动记录、接收附件和写完成事件的次序。把图片交给 `/export` 会返回“不接受附件”，此时你仍应找到同编号的一对事件。

[`settleThrown`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L433-L443) 在异常路径上也会尝试收尾。[`appendLifecycle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L455-L467) 把两条事件放进日志。它们不自动生成用户消息。进程被强制终止时可能只留下半对，恢复代码需要保留这种不确定性。

## 进阶实作　写带有来源的启动记录

```sh
go run ./cmd/learn -deep 140
go test -overlay=./_deep140/overlay.json -v ./internal/commands -run '^TestDeep140'
```

在 `_deep140/registry.go` 重建 [`RunData`](../go/internal/commands/registry.go)，用[进阶测试](../go/internal/commands/deep140_test.go)检查。

沿 [Go 的 runCommand](../go/cmd/dsh/sdk_commands.go) 找到启动记录的唯一入口。将 [TS 的 localCommand](../ts/sdk.ts) 与它并排看。试试 `/goal` 和 `/feedback price`，第一个有 `args` 且值为空字符串，后一个根本没有 `args` 键。把空串跟“没有这个键”分开，是下一章检查隐私的前提。

[139 为什么斜杠文字也能发给模型](139-queryroute.md) ← [全书目录](README.md) → [141 省略启动参数之后反馈去了哪里](141-feedback.md)
