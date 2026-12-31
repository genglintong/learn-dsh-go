# 364 同一批更新哪些必须等重启

这一次有人同时改了价格、宿主启动逻辑，以及一个自己安装的旁路插件。三个文件一起到达。遇到一个不能更新的文件就退出，会让本来可以单独处理的库存也无法更新。反过来全停，宿主本身可能就无法完成恢复。

在 `go` 目录运行

```sh
go run ./cmd/learn 364
go test -v ./_work -run '^Test364'
```

在 `_work/364_holdmodule.go` 补全 `ReplacementReason`。先读[用例](../go/learn/364_holdmodule_test.go)，再对照[参考实现](../go/learn/364_holdmodule.go)。

## 把决定写进一张表

先为每个变更文件单独找出上章的实例归属。把没有托管入口的实例记成空名字，然后按顺序判断。

| 引用者包含宿主 | 所有实例都能重建 | 文件结果 |
| --- | --- | --- |
| 是 | 任意 | host-module |
| 否 | 否 | unmanaged-plugin |
| 否 | 是 | 进入替换计划 |

这里有个边界。文件没有运行中的实例，也不涉及宿主，此时只需处理关联的模块缓存。不能因为归属表长度为零就判断它含有未托管实例。

原版 DSH 的 [`reason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L850-L856) 把宿主保护放在前面。能处理的文件才继续填充 [`evicted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L854-L864) 以及相邻的清单、插件和实例集合。进入 [`stopPlanned`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L886-L893) 以后才开始动运行环境。先计划后执行，至少不会在遍历到一半时把自己正在遍历的实例删掉。

## 进阶实作　分开生成停用清单和待重启清单

```sh
go run ./cmd/learn -deep 364
go test -overlay=./_deep364/overlay.json -v ./internal/hmr -run '^TestDeep364'
```

在 `_deep364/graph.go` 重建 [`PlanReplacement`](../go/internal/hmr/graph.go)，用[进阶测试](../go/internal/hmr/deep364_test.go)检查。

## 用四个文件验证隔离

进阶测试中 a 和 d 都影响价格，b 连到未托管项，c 同时连到宿主与未托管项。先写下预期，再执行测试。c 要记录宿主原因，b 单独记录未托管原因。价格有两个运行实例，计划里应只有一个价格插件、两个实例。d 不应把它们重复追加。

对照 [TS 的 planReplacement](../ts/hmr.ts)，再观察 [Go 配置重组](../go/internal/plugin/hot.go)如何保留推迟项的文件记录。这一章讨论配置协调中的逐文件计划。稍后独立的源码替换接口对含有未决项的批次采用保守策略，整批暂缓，别把两条调用路径混在一起。

[363 一个子实例究竟归谁停](363-fiberowner.md) ← [全书目录](README.md) → [365 两个依赖环只有一个需要更新](365-updatecycle.md)
