# 119 一份分支日志为何有两份身份

## 为什么只取第一条和只取最后一条都不可靠

[第 24 章](24-followup.md)从根复制完成过的回合，根没有自己的子任务描述。现在改成让 price 创建 tax，完成第一轮，再收到追问并分叉出 math。根因藏在复制动作里，先前的回合已经包括 price 自己的身份和 tax 的登记。

在 `go` 目录运行

```sh
go run ./cmd/learn 119
go test -v ./_work -run '^Test119'
```

在 `_work/119_forkowner.go` 补全 `BranchIdentity`。先读[用例](../go/learn/119_forkowner_test.go)，再对照[参考实现](../go/learn/119_forkowner.go)。

## 给一条真实路径画出边界

下表省去与归属无关的模型事件。小练习把两种 `session/end-seed` 分别写成 `inherit` 和 `resume`。

| 所属 | 磁盘上能看到什么 | 重新打开 math 如何使用 |
| --- | --- | --- |
| 父历史 | price 的 `subagent/descriptor`，tax 的 `subagent/catalog`，`turn/end` | 给模型保留已完成的上下文 |
| 分界 | `session/end-seed` 且 `inherited=true` | 在这里结束继承计数，清开运行状态 |
| 当前成员 | math 的 `subagent/descriptor` 和自己的回合 | 只能用这一段的身份与新增目录继续工作 |
| 普通重开 | `session/end-seed` 且没有继承标记 | 接续当前段，不再换身份 |

旧实现看见第二条描述就报损坏，真实的两层分叉无法启动。若简单改取最后一条，重复追加的身份又能篡改接管对象。要求后续每条描述之前严格出现 `turn/end` 和继承标记。加入普通重开后再追加一条伪描述，检查它会被拒绝。

## 沿原版 DSH 的四个函数走一遍

[`completedTurnPrefix`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent-fork-in-process/src/index.ts#L46-L52) 截到最后一轮结束。[`restoreTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1427-L1446) 从继承长度之后开始取事件，再把这一段交给 [`foldSubagentDescriptor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/descriptor.ts#L256-L262) 找第一条身份。[`subagentCatalogProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/catalog.ts#L130-L140) 同样跳过继承的登记，因此不能出现虚假的 `price/math/tax`。

[Go](../go/cmd/dsh/sdk_child_fork.go)与 [TS](../ts/sdk-child-fork.ts)独立校验 V4 边界，课程还拒绝本段内重复身份。Go 还在[回放时](../go/cmd/dsh/sdk_recover.go)重置待发消息、权限与当前成员目录，已完成的上下文仍可参与下一轮。

## 进阶实作　找出真正属于分支的身份行

```sh
go run ./cmd/learn -deep 119
go test -overlay=./_deep119/overlay.json -v ./cmd/dsh -run '^TestDeep119'
```

在 `_deep119/sdk_child_fork.go` 重建 [`descriptorPosition`](../go/cmd/dsh/sdk_child_fork.go)，用[进阶测试](../go/cmd/dsh/deep119_test.go)检查。

## 怎样知道修对了

```sh
# 仓库根目录
node --test --test-name-pattern='SDK nested .* (reopens a seeded|keeps the original inherited)' tests/contract.mjs
```

[同题测试](../tests/sdk-nested.mjs)检查历史里能找到报价问题，目录里没有多出来的 tax，重开时只有 math 获得新执行。再看[第 112 章](112-logack.md)的日志交付。新分支继承了多少条事件要一直保持，已确认到哪里则会向前移动。若每次估算上下文时都把继承长度清零，第一次发送就错了。若每次遇到重开标记都改写，第二次才会错。测试分别核对这两个请求，只用回环地址和合成数据。

[118 父任务退出后谁还能叫停孙任务](118-stopbranch.md) ← [全书目录](README.md) → [120 在线状态和磁盘记录算几份会话](120-twosources.md)
