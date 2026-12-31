# 369 新代码能加载再停旧库存

现在先不改配置，直接编辑库存与购物车的实现。库存新代码合法，购物车新代码却无法导入。若边读边替换，第一个插件可能已经换成新版，第二个还在用旧版。把启动动作往后推，先准备一份完整的候选表。

在 `go` 目录运行

```sh
go run ./cmd/learn 369
go test -v ./_work -run '^Test369'
```

在 `_work/369_preparesource.go` 补全 `StageFactories`。先读[用例](../go/learn/369_preparesource_test.go)，再对照[参考实现](../go/learn/369_preparesource.go)。

## 先分清模块与实例

假设三个实例依次使用 `stock, cart, stock`。两份库存实例共用同一模块，可以只准备一次实现，但稍后仍要分别拿各自的配置启动。

1. 只遍历仍在运行、确实受改动影响的实例。早就停用的插件即使姗姗来迟地发来文件通知，也不能借此复活。
2. 准备 stock 的启动函数，先放在本轮局部表里。此时不调用停止函数。
3. 准备 cart，如果失败就放弃这批候选。第一项准备好也没有动过运行中的实例。

原版 DSH 的 [`loadDependencies`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L624-L640) 先找出依赖变动的插件，[`generations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L652-L662) 记下旧运行实例及其入口配置，[`importRemaining`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L668-L681) 则在开始切换之前完成同批导入。导入阶段失败会还原此前移出的模块缓存。

## 进阶实作　构造完整的候选批次

```sh
go run ./cmd/learn -deep 369
go test -overlay=./_deep369/overlay.json -v ./internal/plugin -run '^TestDeep369'
```

在 `_deep369/source_reload.go` 重建 [`candidates`](../go/internal/plugin/source_reload.go)，用[进阶测试](../go/internal/plugin/deep369_test.go)检查。

## 为什么返回一个函数

把 [Go 实验加载器](../go/internal/plugin/source_reload_test.go) 的 `Prepare` 分两层读。第一层从文件读出版本并检查能否加载，第二层返回真正启动实例的函数。这个函数捕获本次读到的版本，之后即便文件被改坏，也有机会再次启动旧实现。

在进阶测试中让第二个文件导入失败。此时记录必须只有 `start1, starta`，不能出现任何 stop。修好后故意倒过来传两个路径，还把一个路径重复传两遍。运行顺序仍应以实例表为准。

对照 [TS 的 prepare 与 activate](../ts/plugin-hot.ts)。原版实验导入临时 JavaScript，课堂双端只运行宿主显式登记的工厂。配置编辑或模型工具都不会把一个任意文件变成可执行程序。

[368 配置一样为什么有时必须再跑一次](368-profilestamp.md) ← [全书目录](README.md) → [370 第二个插件启动失败该恢复几个](370-swapattempt.md)
