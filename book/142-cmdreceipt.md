# 142 收到命令回执后还要不要等

## 已经收到成功，为什么还在加载

用户输入 `/plan check`。界面马上收到“已进入计划模式”，稍后才显示模型生成的计划。若你用第一条回复关闭加载状态，用户会以为模型已经给出了完整计划。反过来，直接在宿主提交 `/export` 后去等 SDK 通知，就可能永远等不到。

在 `go` 目录运行

```sh
go run ./cmd/learn 142
go test -v ./_work -run '^Test142'
```

在 `_work/142_cmdreceipt.go` 补全 `CommandStage`。先读[用例](../go/learn/142_cmdreceipt_test.go)，再对照[参考实现](../go/learn/142_cmdreceipt.go)。

## 把一次输入拆成三件事

1. **处理器返回。** 执行器写完 `command/done`，给调用者回执。这时可能刚刚把用户输入放进队列。
2. **相关工作结束。** 带消息的计划要观察这次输入引起的模型工作。仅查看目标状态通常没有关联输入，可以立即完成。练习里的 `idle` 指本次排队工作已处理完。
3. **SDK 结算。** 只有经 `session/query` 建立的观察者才发布 `session.query.completed`。直接的 `commands/execute` 在本课程里只领原生回执。原生命令失败也通过回执里的 `kind` 判断。

| 输入 | 谁接收 | 还要观察什么 |
| --- | --- | --- |
| `/export` | 宿主 | 网页下载是否成功 |
| `/goal` 查看状态 | SDK 查询 | 当前命令的完成通知 |
| `/plan check` | SDK 查询 | 被接收的输入对应的回合与完成通知 |
| `/plan off` 加一张图片 | SDK 查询 | 附件错误，计划状态不能改变 |

故意把等待条件写成“整个会话空闲”。当另一条消息正在生成而这次只查目标时，结果会被无关工作拖住。再试相反的错误，看到处理器成功就立即结算，排队输入的最终回复会丢失。

## 原版 DSH 如何关联两种结果

导出的 [`REQUESTED`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/index.ts#L70-L89) 只说明宿主收到了请求。要兑现下载，网页还需要发出另一条请求。SDK 入口由查询观察者的 [`accept`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L103-L115) 保存执行结果，[`check`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L130-L151) 核对错误、输入、空闲与目标终态，最后 [`finish`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L153-L162) 只通知一次并撤下监听器。练习压缩了目标分支，真正的目标可能跨多个回合。

## 进阶实作　按入口封装回执和来源序号

```sh
go run ./cmd/learn -deep 142
go test -overlay=./_deep142/overlay.json -v ./cmd/dsh -run '^TestDeep142'
```

在 `_deep142/sdk_commands.go` 重建 [`commandResponse`](../go/cmd/dsh/sdk_commands.go)，用[进阶测试](../go/cmd/dsh/deep142_test.go)检查。

对照 [TS 的 replyCommand](../ts/sdk.ts) 看外层结构。Go 事件内部使用从 1 开始的序号，原生日志从 0 开始。复制结果再转换 `sourceEventSeq`，测试会确认原值没有被覆盖。不要把来源事件序号当作命令编号。

在仓库根目录运行完整实验。它会读[命令配置](../examples/commands.patch.yml)，两个运行时各自在临时目录启动。原版组件与发行版的加入方法见[三端对照](../docs/original-dsh.md#同一句反馈的两条路径)。

```sh
npm run build
node --test --test-name-pattern='SDK commands ' tests/contract.mjs
```

重点看重开的六种组合。只有课程宿主生产这些控制器记录，原版 SDK 可以作为读取端。没有设置原版路径时默认只验 Go 与 TS 的四种组合。

[141 省略启动参数之后反馈去了哪里](141-feedback.md) ← [全书目录](README.md) → [143 导出一份能读的会话记录](143-viewblocks.md)
