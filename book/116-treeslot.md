# 116 为什么孙任务也会占用最后一个名额

## 明明有两个空闲助手，为什么不能再开一个

第 22 章把登记成员和在线成员分开了。现在让 `price` 在运行时启动 `price/math`，另一个已经结束的成员 `tax` 仍在目录。上限设为 2。此时新增 `stock` 和追问 `tax` 都会被拒绝，发消息给正在计算的 `price/math` 却能成功。

在 `go` 目录运行

```sh
go run ./cmd/learn 116
go test -v ./_work -run '^Test116'
```

在 `_work/116_treeslot.go` 补全 `CanActivate`。先读[用例](../go/learn/116_treeslot_test.go)，再对照[参考实现](../go/learn/116_treeslot.go)。

## 用一个根级计数器推演

| 时刻 | 操作 | 已占名额 | 预期 |
| --- | --- | --- | --- |
| ① | 根启动 price | 1 | 根自己不占名额 |
| ② | price 启动 math | 2 | 孙任务与父级共享上限 |
| ③ | 追问 math | 2 | 送到同一个收件箱 |
| ④ | 重开 tax | 2 | 满额，目录不变 |
| ⑤ | price 结束，再重开 tax | 2 | 先回到 1，再回到 2 |

先故意用 `len(live)`，观察一个值为 `false` 的旧成员怎样让程序误报满额。改为先查目标是否已有执行，再只数值为真的项目。这个小函数只作决定。真正处理并发时，检查和占用之间不能让另一个创建者插进来。

## 原版 DSH 怎样借出和归还名额

[`deliverToMember`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1371-L1404) 按收件人协调已有执行和冷恢复。[`materialize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L894-L905) 从树根的池子取得名额，纯维护操作有例外，创建失败需要归还。[`ActivationPool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/activation.ts#L16-L40) 每次产生独立的占位符，释放函数删除自己那一项。[`releaseSlot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1301-L1314) 出现在清理执行资源之后，目录记录可以继续存在。

在 [Go 创建路径](../go/cmd/dsh/sdk_spawn.go)和[重开路径](../go/cmd/dsh/sdk_message.go)中找到同一处检查。占用和归还都受根锁保护，先返回的错误不会留下新增计数。Go 通过生命周期集中释放，若重复减一同样会损坏计数。[TS 入口](../ts/sdk.ts)通过根目录串行执行准入，用在线表大小判断占用。

## 进阶实作　把创建与唤醒接到同一个名额判断

```sh
go run ./cmd/learn -deep 116
go test -overlay=./_deep116/overlay.json -v ./cmd/dsh -run '^TestDeep116'
```

在 `_deep116/sdk_tree.go` 重建 [`checkChildSlotLocked`](../go/cmd/dsh/sdk_tree.go)，用[进阶测试](../go/cmd/dsh/deep116_test.go)检查。

在根目录跑 `node --test --test-name-pattern='SDK nested .* (holds one|can delegate to depth three)' tests/contract.mjs`。第一组故意给足深度，只给一个名额。应看到 `ACTIVATION_LIMIT_REACHED`。第二组给三个层级足够空间，等到全树收尾后确认 `running=0`。把满额与第 114 章的深度拒绝区分开，重试时才知道该等待还是改任务拆分。

[115 两位同名助手怎样找到彼此](115-agentpath.md) ← [全书目录](README.md) → [117 重启以后怎样按顺序列出整棵树](117-preorder.md)
