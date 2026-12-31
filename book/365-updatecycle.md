# 365 两个依赖环只有一个需要更新

前面沿反向边问谁用了价格。现在换个问题，源码编辑时从一个变化入口往下读依赖，如果看到了某个环，这个环一定也需要重载吗？先把两张图合在一起，再用手指从入口出发走一遍。

在 `go` 目录运行

```sh
go run ./cmd/learn 365
go test -v ./_work -run '^Test365'
```

在 `_work/365_updatecycle.go` 补全 `LinkedCycle`。先读[用例](../go/learn/365_updatecycle_test.go)，再对照[参考实现](../go/learn/365_updatecycle.go)。

## 从入口能走到，也要能走回来

```text
a → b → c → a
a → x → y → x
```

入口 a 直接变化。顺着源码中的引用方向，五个名字都能到达。可从 x 和 y 出发，无论绕几圈也走不回 a。只要一个节点被另一个活跃节点引用就算它需要更新，这个判断会多选一整条支路。

第一遍遍历找出从 a 出发能到的本地节点。第二步把这些边反过来记，第三步再从 a 访问反向图。返回顺序是 `a, c, b`，这是反向遍历顺序，和插件实际停启次序无关。把 c 的引用改为 b，结果只剩 a。

## 原版怎样停下反复判断

原版 DSH 的 [`isExcluded`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L535-L548) 先排除宿主外部依赖、内置模块与安装目录中的依赖。[`isAccepted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L551-L574) 从已经接受的变更向外传播。每轮记录有没有新增判断，走到 [`declined`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L570-L588) 时，没有取得进展的环就不会继续占用下一轮。

## 进阶实作　从本地依赖中剔除无关的环

```sh
go run ./cmd/learn -deep 365
go test -overlay=./_deep365/overlay.json -v ./internal/hmr -run '^TestDeep365'
```

在 `_deep365/graph.go` 重建 [`AnalyzeChanges`](../go/internal/hmr/graph.go)，用[进阶测试](../go/internal/hmr/deep365_test.go)检查。

进阶测试再加一个外部模块，即使它指回 a 也不能进入接受集。Go 的 `AnalyzeChanges` 和 [TS 的 analyzeChanges](../ts/hmr.ts)使用图遍历解决接受集合问题，原版通过逐轮推进完成判断。对照时比较集合，别要求遍历顺序一样。

这一小步得到的是源码分析的中间结果。原版后面还要从每个插件查它加载的依赖。课堂宿主从注册时声明的依赖建立反向图来选实例，没有接管 Node 的模块加载器，也不会直接执行刚写入文件的程序。

[364 同一批更新哪些必须等重启](364-holdmodule.md) ← [全书目录](README.md) → [366 替换源码为什么要重新读包清单](366-manifestwalk.md)
