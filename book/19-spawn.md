# 19 子任务还没启动完，名字归谁

上一章从父会话的某个位置继续。现在换一个需求。父 Agent 拿到一笔订单，把“查目录”和“算三件商品的总价”分别交出去。查价只需要数量，为什么要让它看见用户和客服的整段对话？

先把三个动作拆开。**分支**复制选中的过去。**委派**给另一个执行者一份任务。**回执**只说明这项任务被接收。原版 DSH 有从空历史开始的 spawn，也有继承历史的 fork。本章只走前者。

## 1　先看一个假的成功

在 `go` 目录执行下面两行。

```sh
go run ./cmd/learn 19
go test -v ./_work -run '^Test19([^0-9]|$)'
```

起点的 `StartChild` 看起来很合理。没名字就叫 `agent-1`，有名字就直接用，调用 `admit`，把回执还给父任务。打开 [Test19Spawn](../go/learn/19_spawn_test.go)，你会看到两次完全相同的请求都进了 `admit`。预期只进一次，实际两次。**第二个名字得在启动之前被挡住。** 如果 `admit` 已经开始请求模型，再检查重复就晚了。

用笔画两列，左列写请求 A，右列写 B。两人都先查名字是否空闲。给第一列的“检查”和“写入”之间插入一次等待，让第二列走到同一行。即使每一次读写 map 都单独加锁，两边也可能同时得到“空闲”。Go 的竞态检查能帮你发现未同步的访问，这里的错误还可能出现在每次访问都同步的程序里。

## 2　给“正在启动”一个位置

第 12 章把运行中的工具计入并发数。这里也要把启动中的名字算进去。打开 [ChildNames.Reserve](../go/harness/delegate.go)，先只读 `used` 的三个状态。表里是 [Test19PendingName](../go/learn/19_spawn_test.go) 真正制造的时序。

| 操作 | agent-1 | agent-2 | 返回给谁 |
| --- | --- | --- | --- |
| A 没指定名字，抢到第一个位置 | 已预留 | 空 | A 进入启动回调，暂时被挡住 |
| B 也没指定名字 | 已预留 | 已预留 | B 拿到第二个位置 |
| B 启动成功 | 已预留 | 已发布 | 父任务收到 B 的回执 |
| A 启动失败 | 空 | 已发布 | 父任务只拿到错误 |
| C 新申请 | 已发布 | 已发布 | C 重新用了第一个名字 |

这里的 map 是 `map[string]bool`。`used[name] == false` 包含“还没有这个键”和“有键，正在启动”。所以检查冲突要写 `_, taken := used[name]`。只要键存在就不能再用。**先加锁，选名和占位一起做，解锁后再调用可能阻塞的代码。**

为什么还要固定住名字？调用方传来的是 `*string`。`nil` 表示自动分配，指向空串表示提供了非法名字。取出字符串后使用值，避免稍后的收尾动作依赖指针里的新内容。

## 3　用一次 defer 处理两条返回路径

在 `_work/19_spawn.go` 修改 `StartChild`。读一下 `Admit` 的约定。它把任务交出去就可以返回。返回错误表示任务没有发布。如果远端可能已经接收，单凭超时就释放名字会导致重复执行，这个接口只适合本章能确定结果的本机交接。

先把下面这个**故意少一步**的版本放进 `StartChild`。检查沿用第 01 章，传给 `admit` 的任务要保留原始空格。`code` 只有非空时才能当作错误返回，原因和第 14 章相同。

```go
var empty harness.Activation
if err := checkPrompt(ctx, prompt); err != nil {
    return empty, err
}
name, finish, code := names.Reserve(requested)
if code != "" {
    return empty, code
}
defer finish(false)
if err := admit(ctx, name, prompt); err != nil {
    return empty, err
}
// 在哪一行才能确定名字要一直保留？
return harness.Activation{Kind: "activation", Name: name}, nil
```

运行 `go test -v ./_work -run '^Test19Spawn$'`。明明已经预留了名字，为什么 `price` 还是启动两次？第一次 `admit` 成功后，`return` 触发 `defer finish(false)`，刚拿到的名字又被释放了。

在注释处补上 `finish(true)`。重新运行测试。现在成功时把名字从“预留”改成“已发布”，失败时则交回原位置。再看 `Test19PendingName`，它能抓住另一种错误。若把 `finish(true)` 移到 `admit` 之前，A 启动失败后，C 拿不到空出来的 `agent-1`。

回头找 `sync.Once`。成功路径显式提交一次，返回时又会执行延迟的释放。两个动作共享同一个 `Once`，第一个会生效。旧的释放函数即使又被调用，也不能误删之后的新申请。试着把成功分支也改成 `defer finish(true)`。按 Go 后进先出的顺序，哪一个会先进入 `Once`？若再把它移到启动回调之前，失败时会发生什么？

```sh
go test -race -count=10 -v ./_work -run '^Test19([^0-9]|$)'
```

正确时应反复看到 `占用 agent-1 → 分配 agent-2 → 失败释放 → 再用 agent-1`。测试用两个通道控制交错，不依赖机器快慢。当前平台没有竞态检测器时，去掉 `-race` 仍可复现顺序。

## 4　原版 DSH 怎样接住一次委派

按执行顺序读。先在每个位置圈出“谁拥有这个状态”，再看失败后谁负责收尾。

| 原版入口 | 要看的决定 | Go 中对照哪一行 |
| --- | --- | --- |
| [`startActivation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L345-L358) | 工具传入调用者的取消信号和 `delivery: 'parent'`。返回值只有种类和名字 | `StartChild` 构造回执。没有价格字段 |
| [`isAgentName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L13-L25) | 限制为小写字母开头的 1 到 32 个字符，保留 `lead` | `childName.MatchString` 和保留名检查。空串与省略分开处理 |
| [`reserve`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L66-L86) | 用父 Agent 对象区分范围，选择最小可用的正序号 | 每个父调用各拥有一个 `ChildNames`。Go 在临界区内做检查和占位 |
| [`DUPLICATE_AGENT_NAME`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L87-L100) | 区分名字不合法和同级重名 | `code` 告诉上层哪个规则失败。这时不应进入 `admit` |
| [`release`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L102-L111) | 原版分开管理待发布集合与已经持久化的目录 | 课程只用一个内存 map 加 `sync.Once`，重启后不保留 |
| [`rollbackUnpublished`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1141-L1163) | 接受后开始观察结束状态。没发布时还要释放执行资源与槽位 | 练习只回滚预留。真实启动回调还须自行清理它已打开的资源 |
| [`inheritsParentContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent-spawn-in-process/src/index.ts#L44-L53) | spawn 不复制父对话，初始历史为空 | 课程运行时 `Run(g.ctx, g.worker, g.registry, nil, …)` 的第四个参数 |

再看 [课程 TypeScript 的 ChildNames](../ts/delegate.ts)。同一事件循环内先占位再启动 Promise，过程中没有 `await`。照搬到 Go 时，另一个 goroutine 可能在两行之间运行。两边维持同一条规则，各自使用合适的同步办法。

## 5　把回执和答案分开打印

```sh
go run ./cmd/dsh delegate 'report 3'
```

先只找 `activations[0]`。它是 `{"kind":"activation","name":"price"}`。在 `notices[0].content` 里才会看到 `total:21`。子任务用只读目录工具跑了自己的两次模型请求。它收到的是父模型在工具参数中明确写出的任务。父模型仍可能把敏感内容写进任务，所以空历史只解决了自动继承问题。

把输入换成 `DSH_MAX_ROUNDS=2 go run ./cmd/dsh delegate loop`。子任务需要再调用工具时已经没有轮次。回执有没有变化？先找出 `stopReason` 再回答。下一章让父任务同时接到两份结果，其中一份还可能先到两次。

[练习测试](../go/learn/19_spawn_test.go) · [Go 参考实现](../go/learn/19_spawn.go) · [原版与两端对照](../tests/upstream-delegation.spec.ts)

---

[18 工具执行到一半，怎样从历史分支](18-fork.md) ← [全书目录](README.md) → [20 谁来接住先到的子任务结果](20-delivery.md)
