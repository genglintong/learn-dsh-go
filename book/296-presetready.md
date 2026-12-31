# 296 读库存的插件先写了怎么办

现在按页面阅读顺序声明三项插件。账单要查价格，价格要查库存，库存本身没有依赖。直接顺序调用三个工厂，第一项就会因为价格不存在而失败。让读者碰巧把依赖写在前面只能暂时掩盖这个问题。

在 `go` 目录运行

```sh
go run ./cmd/learn 296
go test -v ./_work -run '^Test296'
```

在 `_work/296_presetready.go` 补全 `MountPasses`。先读[用例](../go/learn/296_presetready_test.go)，再对照[参考实现](../go/learn/296_presetready.go)。

## 让等待的条目再走一轮

把“等待队列”和“已经可用的服务”分别写在纸的两边。一次遍历只保留本轮无法启动的行。

| 轮次 | 开始时等待 | 本轮成功 | 结束时等待 |
| --- | --- | --- | --- |
| 1 | 账单、价格、库存 | 库存 | 账单、价格 |
| 2 | 账单、价格 | 价格 | 账单 |
| 3 | 账单 | 账单 | 空 |

新挂入的服务立刻可用。如果声明顺序反过来，三项可以在同一轮完成。把价格改成也依赖账单，两项会相互等待。进入下一轮前比较队列长度，只要没有任何进展，就应把失败返回给调用者。

再引入第三种输入。库存正常，价格需要一个根本没有安装的服务。此时已经有库存资源需要回收。小实验把成功顺序返回给你，方便手工倒着读一遍。

## 进阶实作　把依赖未齐和启动失败分开

```sh
go run ./cmd/learn -deep 296
go test -overlay=./_deep296/overlay.json -v ./internal/preset -run '^TestDeep296'
```

在 `_deep296/registry.go` 重建 [`activate`](../go/internal/preset/registry.go)，用[进阶测试](../go/internal/preset/deep296_test.go)检查。

## 静态工厂和异步加载的差别

原版 DSH 在 [`activate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L129-L147) 为一次挂载建立独立作用域。[`auditRows`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/mount.ts#L134-L156) 会区分已禁用、从未启动、启动抛错、仍在等待注入。[`diagnostic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L161-L171) 遇到未就绪条目时等待加载器稳定，再检一次。

课程宿主只接纳显式注册的同步工厂。检查 [TypeScript 的 activate](../ts/preset.ts)和 Go 的 `activate`，没有进展就终止的依据是本次没有其他异步服务会自己到来。把这个结论搬到原版会误判正在加载的依赖。

进阶测试先成功装一组，再故意让第二组卡住。第二组已经启动的库存要被清理，第一组仍然可以查询。把它们共用一张表就会破坏这个保证。

[295 两套预设都叫库存服务会串吗](295-presetservice.md) ← [全书目录](README.md) → [297 预设还在列表里就一定能用吗](297-presetlease.md)
