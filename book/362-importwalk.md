# 362 改了价格模块哪些插件要重载

监听器说价格文件变了，运行表里却只有库存和购物车。文件名相同才重启的策略找不到它们。现在要回答一个图问题，谁会因为依赖这份价格代码而需要重新加载？

在 `go` 目录运行

```sh
go run ./cmd/learn 362
go test -v ./_work -run '^Test362'
```

在 `_work/362_importwalk.go` 补全 `ImpactedModules`。先读[用例](../go/learn/362_importwalk_test.go)，再对照[参考实现](../go/learn/362_importwalk.go)。

## 顺着相反方向走一遍

在源码中，账单引用库存和购物车，后两者都引用价格。写出每个模块引用的名字后，再用一张表记每个名字被谁引用。

| 文件 | 它引用谁 | 谁引用它 |
| --- | --- | --- |
| price | 无 | stock、cart |
| stock | price | bill |
| cart | price | bill |
| bill | stock、cart | 无 |

从 `price` 开始，队列先是一个名字，读完第一项后变成三个。库存把账单加进来，购物车又发现账单时就跳过。这种按层推进的遍历叫广度优先搜索。给账单添一条指回购物车的边，结果仍应只有四个不同模块。

Go 有一个容易踩的坑。`range queue` 在开始时决定遍历的长度。你把后来发现的名字追加到尾部，循环不会自动处理它们。练习用下标配合每次重新计算的 `len(queue)`，入队时就标记已见。

## 回到真正运行的代码

原版 DSH 的 [`moduleGraph`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L801-L816) 从已经加载的模块读出导入关系，反过来收集使用者。[`affected`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L834-L841) 在迭代集合时加入新名字。读到 [`pluginsOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L874-L879) 才把模块与运行的插件联系起来。找到四个文件，不代表要关闭四个实例。

## 进阶实作　沿使用者方向遍历依赖图

```sh
go run ./cmd/learn -deep 362
go test -overlay=./_deep362/overlay.json -v ./internal/hmr -run '^TestDeep362'
```

在 `_deep362/graph.go` 重建 [`Reach`](../go/internal/hmr/graph.go)，用[进阶测试](../go/internal/hmr/deep362_test.go)检查。

进阶测试从多个入口出发，包含重复名字、环和孤立入口。先把所有入口有序加入，再逐项处理。用 [TS 图计划](../ts/hmr.ts)里的 `Set` 对照 Go 的切片与查重表。原版还会检查 Node 的模块缓存。课程在宿主登记本地实现时显式填写依赖，既能复现这个图，也意味着漏登记一条边就发现不了对应的使用者。

[361 两次更新排队时第一项失败了](361-reloadqueue.md) ← [全书目录](README.md) → [363 一个子实例究竟归谁停](363-fiberowner.md)
