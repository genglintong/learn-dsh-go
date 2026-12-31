# 22 名字还在，为什么可以再派一个孩子

给报价助手一个限制，一次只能请一位同事帮忙。先让 `price` 查单价，再让 `stock` 查库存。查价尚未返回时，第二次委派理应失败。查价已经完成，再试一次，居然还在报满。重启服务后也一样。

在纸上写两行，分别回答**以后还能找谁追问**和**现在还能再启动几个**。如果两行答案都从 `len(children)` 算出来，就能复现这个故障。第 21 章的客户端能等到所有工作结束，这一章回到服务端，让模型自己通过 `list_agents` 看到这两种事实。

## 1　先亲手制造一个永远满员的队伍

在仓库的 `go` 目录运行。只想试本章，可以在生成命令里加 `-solo`，把后续命令的 `_work` 改成 `_solo22`。

```sh
go run ./cmd/learn 22
go test -v ./_work -run '^Test22Lease$'
go test -v ./_work -run '^Test22([^0-9]|$)'
```

打开 [Test22Lease](../go/learn/22_roster_test.go)。`sampleRoster()` 已经登记了 `price`，ID 是 `p1`，上限为 1。到 `delete(r.Live, "p1")` 这里停下。先预测第二次 `Inspect` 的结果，再核对首条失败信息。初始实现会报“price 已结束，应该有空位，实际占用 1/1”。

在 `_work/22_roster.go` 的 `Inspect` 中只改计数，其他先不动。

```go
view := Capacity{Running: len(r.Live), Limit: r.Limit}
return view
```

再跑第一个测试。这次失败向后移了。空位算对了，名单里却找不到 `price`。如果你在结算时也删除了 `Catalog` 的记录，下一章之后的追问将失去收件人。

**原版 DSH 怎么分？** 先看 [`maxActiveSubagents`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/index.ts#L188-L203)，默认的 8 表示同时占用的子任务名额。深度是另一个配置。再进 [`reserve`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/activation.ts#L18-L40)，每次启动单独拿一个 `Symbol`，归还函数只删自己的那一个，重复归还也不会多腾出一位。最后看 [`capacityOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L973-L983)，从调用者找到这棵树的根。另一位用户另起一棵树，不消耗这里的名额。

## 2　把“有这个键”和“它的值为真”分开

`Live` 的类型是 `map[string]bool`。刚接触 Go 的读者可以把它看成一张临时签到表。`busy, present := r.Live["p1"]` 会回答两个问题。`busy` 表示本轮还在跑，`present` 表示执行者仍占着名额。只写 `busy := r.Live["p1"]`，缺键时也会得到 `false`。

| 时刻 | `Catalog` | `Live` | 名单里 `price` 的状态 | 还能派 `stock` 吗 |
| --- | --- | --- | --- | --- |
| 查价中 | p1 | p1 → true | running | 不行 |
| 回合结束，仍在清理资源 | p1 | p1 → false | inactive | 不行 |
| 归还名额 | p1 | 空 | inactive | 可以 |
| 只从旧日志恢复目录 | p1 | 空 | inactive | 可以 |

在阅读器切换“正在收尾”和“已归还名额”。观察最后两行显示的名字和状态，再观察第一行的数字。这里故意拆开了中间态，真实服务的这段窗口可能很短。

在前面的 `return view` 之前加一个局部函数，再按登记顺序调用。别对 `map` 做遍历，Go 没有保证你会先看到谁。

```go
add := func(name, label string, busy bool) {
    status := "inactive"
    if busy { status = "running" }
    line := fmt.Sprintf("%s [%s]", name, status)
    if label != "" { line += " — " + label }
    view.Lines = append(view.Lines, line)
}
add("lead", "root agent", rootBusy)
for _, m := range r.Catalog {
    add(m.Name, m.Label, r.Live[m.ID])
}
```

`lead` 是根，显示在名单第一行，不占子任务名额。原版的 [`statusOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/list-agents.ts#L21-L37) 查询当前回合，找不到活跃实例也会显示 `inactive`。因此，模型不能据此宣布“单价检查通过”。成功与否要沿用[上一章的结束原因](21-tree.md)。

## 3　不要为了一次查询把孩子启动起来

原版 [`observeSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/list-children.ts#L35-L55) 读取持久投影，相当于只取出已经整理好的会话目录。[`listDescendants`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/list-agents.ts#L90-L107) 从根查后代，加入根，过滤不可继续的条目。原版还处理深层路径和诊断行。当前 Go 练习输入已经缩成一层可继续的成员，真实 SDK 会检查 `mode`。[第 117 章](117-preorder.md)再展开整棵树和诊断行。

对照三种读取错误，先猜哪些会让模型误判。

- `range r.Live` 会丢掉所有已经结算的成员。
- 遇到空目录就打开一遍所有子会话，会争用写锁，还可能把历史工作重新跑一遍。
- 查询服务缺失却回答只有根，会让模型误以为可以重用名字。查看 [control.patch.yml](../examples/control.patch.yml) 的 `session-query-sqlite`。原版用它提供查询，课程端从父会话的 `subagent/catalog` 恢复索引，缺服务返回 `SUBAGENT_CONTROL_QUERY_UNAVAILABLE`。

```sh
go test -v -count=1 ./_work -run '^Test22([^0-9]|$)'
```

检查 `Test22Lease` 输出“结算前 1/1，结算后 0/1，目录保留 1 个孩子”。再把计数改成只统计 `true`，单跑 `Test22Draining`。它会找出这次误改。修回后再对照[参考实现](../go/learn/22_roster.go)。

## 进阶实作　让孩子自己查到同一份名单

```sh
go run ./cmd/learn -deep 22
go test -overlay=./_deep22/overlay.json -v ./cmd/dsh -run '^TestDeep22([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep22_test.go)第一次由孩子发起，第二次改由父级发起，另塞入一个只能运行一次的成员。起点只输出标题，还把目录长度当成活跃数。在 `_deep22/sdk_control.go` 实现 `listAgents`。

1. 先调用 `s.lead()` 取根。持有 `root.mu` 读取 `children.active`、上限、目录和根的 `idle`。这里的 `idle` 是“工作结束时关闭的通道”，非空表示还在运行。
2. 跳过 `Mode != "continuable"`。有 `member.live` 时，按根、孩子的顺序加锁读孩子的 `idle`，读完立即释放孩子的锁。别先锁住发起查询的孩子再去锁根，否则两个孩子交叉查询时可能互等。
3. 用 `strings.Builder` 组装和基础练习相同的格式。最后对照 [listAgents](../go/cmd/dsh/sdk_control.go)、[启动和结算](../go/cmd/dsh/sdk_spawn.go) 及 [TS 的 list 和 track](../ts/sdk-spawn.ts)。原版的独立名额能覆盖异步重建，Go 用根锁串行准入，启动成功增加计数，结算交接完毕再减一。TS 维护尚未结算的 Promise 集合。

**多进程验证。** [共用契约](../tests/contract.mjs)里找 `lists running and inactive`。脚本扣住查价的 HTTP 响应，先验证 `ACTIVATION_LIMIT_REACHED`，放行并等待结算，再查一次名单，随后才派库存。特意把后两次调用放进不同模型请求，避免同一批工具并发时，名单恰好读到刚启动的库存。读过第 12 章后，再想想为什么一次查询也不能充当下次启动的预约。

[21 等到树上工作结束](21-tree.md) ← [全书目录](README.md) → [23 消息先到了，为什么还会一直等](23-wake.md)
