# 173 换一个模型询价，会影响下一位同事吗

## 报价员换模型，仓管怎么也跟着换了

设父会话默认使用 `base`。我们希望让报价员临时用 `unit` 处理单价，数量仍由默认模型读取。最省事的写法可能是启动前把宿主的模型字段改掉，等回答完成再改回去。但两个请求同时在等待，第二个成员会在第一个成员改回去之前读到错误值。

在 `go` 目录运行

```sh
go run ./cmd/learn 173
go test -v ./_work -run '^Test173'
```

在 `_work/173_flowroute.go` 补全 `MemberModel`。先读[用例](../go/learn/173_flowroute_test.go)，再对照[参考实现](../go/learn/173_flowroute.go)。

## 让选择跟随本次工作

1. 先只传一个父级名字。练习函数的第二个形参是 `*string`，传 `nil` 表示没有提出覆盖，沿用父级。
2. 传指向 `unit` 的指针，把值复制到局部变量。再给同一个父级传 `nil`，第二次调用应该仍得到 `base`。如果第一次调用能改掉父级，测试就在这里暴露。
3. 传一个指向空串的指针。显式空值交给后面的校验拒绝。把它和没有提出覆盖混在一起，会让调用人误以为选中的路由成功了。
4. 进阶函数还要核对上下文容量。换模型后仍沿用旧容量会算错何时需要压缩。恢复普通会话时也不应带上上一次询价的临时选择。

## 原版 DSH 在哪里交出选择权

从 [`readAgentOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L230-L243) 读出可选字段，到 [`agentOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/host.ts#L215-L234) 看它们何时进入子任务。注意同一个函数里还有 [`delivery`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/host.ts#L218-L233)。调用方接收返回值，孩子完成时不需要额外唤醒一次父模型。选择哪个模型、把结果交给谁，是两项独立决定。

## 进阶实作　限定模型选择的生效范围

```sh
go run ./cmd/learn -deep 173
go test -overlay=./_deep173/overlay.json -v ./cmd/dsh -run '^TestDeep173'
```

在 `_deep173/sdk_workflow.go` 重建 [`activeContext`](../go/cmd/dsh/sdk_workflow.go)，用[进阶测试](../go/cmd/dsh/deep173_test.go)检查。

读 [Go 的 startWorkflowChild](../go/cmd/dsh/sdk_workflow.go) 和 [TS 的 startMember](../ts/sdk.ts)，追到两端发送下一条模型请求的位置。课程目前只接受运行时已装配的提供方。跨提供方切换在创建成员目录前失败。用[回环合同测试](../tests/sdk-workflow.mjs)里的 `overrides the child model` 检查实际请求体，不能只看事件里打印的名字。

[172 单价明明是数字，为何命中两次也算错](172-flowunion.md) ← [全书目录](README.md) → [174 先报七再报九，哪一次可以写入结果](174-flowcommit.md)
