# 115 两位同名助手怎样找到彼此

## 两个 math，谁来回答报价问题

先画出 `lead → price → math` 和 `lead → tax → math`。这两个末端任务名字相同，工作和历史互相独立。如果把所有名字塞进一张以短名为键的表，后注册的任务要么失败，要么覆盖前者。

在 `go` 目录运行

```sh
go run ./cmd/learn 115
go test -v ./_work -run '^Test115'
```

在 `_work/115_agentpath.go` 补全 `NameBranch`。先读[用例](../go/learn/115_agentpath_test.go)，再对照[参考实现](../go/learn/115_agentpath.go)。

## 将本地登记与收件地址分开

| 写入位置 | 应写的值 | 谁需要它 |
| --- | --- | --- |
| price 的目录 | `math` | 只检查自己的孩子是否重名 |
| price 的工具结果 | `price/math` | 让模型知道怎样继续联系 |
| math 的持久头 | 父会话编号、深度 2 | 重开时核对这份日志的归属 |
| 根的内存索引 | 完整地址指向成员编号 | 收信和查找，随进程消失后可重建 |

先让 `NameBranch` 直接返回短名，看第二条断言失败。再试试无条件拼接，会得到 `lead/price/math`。根是地址解析的起点，约定直接孩子省略根。把这条规则放在一处，启动、展示、发信就能使用同一结果。

## 看原版 DSH 怎样避免先查后写的竞态

[`SiblingNameReservations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L67-L88) 用父实例划定范围，同时检查已经提交和正在创建的名字。设想新建文件需要等待，若先等待再占名，两个请求就都能在等待前看到空位。[`joinAgentPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L33-L38) 在名字确定后连接各段。原版还认识没有名字的旧成员，会保留用编号寻址的途径。

收到 `send_message` 后，[`resolveAgentPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/list-children.ts#L143-L161) 从根查 `price`，再到它的目录查 `math`。课程的 [Go 目录](../go/cmd/dsh/sdk_tree.go)与 [TS 目录](../ts/sdk-spawn.ts)在重开时建立可达成员索引。模型给出的斜线文本只用于匹配这棵树的地址。真正打开的是已经登记过、父级和创建时间都能核对的会话。

## 进阶实作　把局部名称变成完整路径

```sh
go run ./cmd/learn -deep 115
go test -overlay=./_deep115/overlay.json -v ./internal/agenttree -run '^TestDeep115'
```

在 `_deep115/tree.go` 重建 [`ChildPath`](../go/internal/agenttree/tree.go)，用[进阶测试](../go/internal/agenttree/deep115_test.go)检查。

## 用追问证明没有串话

在仓库根运行 `node --test --test-name-pattern='SDK nested .* gives siblings' tests/contract.mjs`。先观察清单顺序，再看重开后的 `subagent.started`。它应包含 price 和它的 math 的编号。税费分支的 math 没有收到任何事件。只检查回复正文会漏掉一种错误，两个助手完全可能给出同一个数字。

[114 子任务还能继续派活吗](114-depth.md) ← [全书目录](README.md) → [116 为什么孙任务也会占用最后一个名额](116-treeslot.md)
