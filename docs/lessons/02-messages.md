# 消息与回合状态

把只有一次 Complete 的函数演进成可结束的状态机。工具的具体执行留到下一单元细拆。

从 lesson-01 开始，对照 lesson-02。本单元阶段门禁用 `npm run lesson -- 02`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/runtime.go](../../go/harness/runtime.go)、[TS runtime.ts](../../ts/runtime.ts)。再沿调用查看 [Go cmd/dsh/main.go](../../go/cmd/dsh/main.go)、[TS cli.ts](../../ts/cli.ts)。上游从 [源码索引](../sources.md) 找 agent.ts 的消息落点与模型循环。

## 011 区分 turn 和 round

一次用户输入开启一个 turn。每次调用模型占用一个 round。

**动手**　运行 `report 3`，统计 `turn.started` 和 `model.request` 的次数。

**验收**　一个 turn 占两个 round，第二次请求的 `round` 是 2。

## 012 按角色维护消息表

模型需要按顺序接收用户输入、助手行为和工具结果。

**动手**　先为 `status` 写手工消息表，再在运行时进入第二次 Complete 前对照。

**验收**　角色序列是 user、assistant、tool。最终答复返回后再出现末尾 assistant。

## 013 先记录助手的调用声明

工具响应的关联 ID 需要先出现在一条助手消息中。

**动手**　在练习实现中交换助手和工具消息的 append 次序，再跟踪第二次 Complete 的输入。

**验收**　正确请求中 assistant 声明在前，引用它的 tool 消息在后。

## 014 文本回复是结束条件

模型没有请求工具时，回合直接完成。

**动手**　对照 `hello` 和 `status` 两个输入，分别标出检查调用数量的结果。

**验收**　`hello` 走一次就结束，`status` 执行工具后才走第二次。

## 015 同一回合回填多个结果

一条助手消息可能要求一次调多个工具，下一轮需要全部回填。

**动手**　运行 `report 3`，在代码中追踪同一次 round 的两次追加。

**验收**　round 1 内依次取得状态和金额，round 2 收到两条独立 tool 消息。

## 016 序号和轮次是两种计数

多个观察事件可以同属于同一个模型 round。

**动手**　筛出 `report 3` 的工具事件并列出每条 seq 和 round。

**验收**　四条工具事件 seq 为 3 到 6，round 都为 1。

## 017 从配置读回合上限

装配读取环境。运行时只接收解析和检查后的整数。

**动手**　设置 `DSH_MAX_ROUNDS=1` 运行 `hello` 和 `status`，再用 `DSH_MAX_ROUNDS=1.5`。

**验收**　分别成功、`round_limit`、`invalid_config`。

## 018 最后一轮拒绝新的执行

剩余预算不足以回填工具结果时，先终止以免做无用工作。

**动手**　在工具 dispatch 上插入计数器，用 `DSH_MAX_ROUNDS=1` 运行 `status`。

**验收**　运行时先失败，计数仍是 0。

## 019 故意构造不会结束的模型

可靠的门禁需要稳定复现循环。脚本模型用固定输入连续发出调用。

**动手**　运行 `DSH_MAX_ROUNDS=2 go_dsh run loop`，再运行 TS 对应命令。

**验收**　两边均退出 1，stderr 为 `round_limit`，stdout 为空。

## 020 把事件转换成状态图

条件分支的组合适合用状态图审读，避免误把工具异常直接当成 turn 失败。

**动手**　画出请求、工具回填、完成、耗尽四个节点。用 `total bad` 和 `loop` 各走一遍。

**验收**　前者回填错误后完成。后者预算耗尽失败。图包含回填返回模型请求的边。

[返回课程索引](README.md)
