# 77 前置任务也在等我，怎么找出那个环

定价 A 做完才能算合计 B，合计出来才能写报告 C。现在有人给 A 加了一条新要求，“等报告写完再定价”。每张卡的负责人都能解释自己在等谁，整个团队却永远不会开始。

## 第一步　把“等”画成有方向的边

在 `go` 目录运行

```sh
go run ./cmd/learn 77
go test -v ./_work -run '^Test77'
```

在 `_work/77_blockers.go` 补全 `BlockerLoop`。先读[用例](../go/learn/77_blockers_test.go)，再对照[参考实现](../go/learn/77_blockers.go)。

在纸上写 `C → B → A`，箭头从等待者指向前置任务。再加一条 `D → A`。程序中的同一份图可以写成下面这样。

```go
graph := map[string][]string{
    "A": {}, "B": {"A"}, "C": {"B"}, "D": {"A"},
}
```

保留这张图作为已经同意的版本。每个实验过后都回到它，别把上一个实验的箭头带到下一个。

## 第二步　只沿新增的等待关系走

1. 试着把 A 的前置列表替换成 `[C]`。从 C 开始，经过 B 又遇到 A。画回 A 的那条线就是拒绝修改的证据。
2. 让 C 同时等 B 和 D。两条路径最终都走到 A，却没有回到 C。这是共同依赖，可以通过。
3. 让 C 等自己。第一次判断就应该命中，不能漏掉长度为一的环。
4. 把 C 的前置列表清空。没有新的出边，就不需要遍历其他分支。

旧图已经没有环，只改一个节点的出边，新环一定经过这个节点。于是小函数只问“能不能走回起点”。写一个递归闭包 `reaches`，先比较目标，再跳过本轮已经走过的节点。Go 里先声明 `var reaches func(string) bool` 再赋函数，函数体内就能递归使用它。每个节点至多展开一次。删掉访问记录后，很多条分支汇合时会重复做大量工作。

## 第三步　对照原版 DSH，为什么还需要另一份集合

[`dependencies`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L245-L263) 先处理一张卡直接给出的列表。等到 [`assertTaskGraphCandidate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-graph.ts#L26-L52)，任务板把修改后的卡临时放到索引里，移走已删除的卡，连同其他卡一起验证。现在入口还要处理从日志恢复的图，不能预设已有部分可靠。

在 [`visiting`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-graph.ts#L54-L68) 暂停一下。当前调用栈上有 `C、B、A`，从 A 返回后便移除 A。之后从 D 再来，发现 A 已经检查完，可以跳过。如果只要见过就报环，第二个实验会失败。如果只要见过就返回成功，又会放过第一个实验。

## 进阶实作　校验候选图并保留原图

```sh
go run ./cmd/learn -deep 77
go test -overlay=./_deep77/overlay.json -v ./internal/team -run '^TestDeep77'
```

在 `_deep77/board.go` 重建 [`CheckGraph`](../go/internal/team/board.go)，用[进阶测试](../go/internal/team/deep77_test.go)检查。

对照 [Go 的 Board.CheckGraph](../go/internal/team/board.go) 与 [TypeScript 的 validateGraph](../ts/team-board.ts)。为检查单独建索引，不要对 `b.tasks` 里的元素直接赋值。检查重复、缺少前置和环三类问题。通过也只代表这次候选值得提交。

最后删除 A，看 B 的前置关系会指向哪里。原版的 [`dependent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-board.ts#L208-L216) 先向调用者指出仍在等 A 的任务。进阶测试直接调用更底层的图检查，看到的是引用了不存在的节点。比较这两层的报错，你就能决定面向人的提示应该放在哪一层。

[76 两个成员同时认领，会看到哪一种失败](76-claim.md) ← [全书目录](README.md) → [78 两张卡都要写同一个目录，会拦住谁](78-scopes.md)
