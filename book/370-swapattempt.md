# 370 第二个插件启动失败该恢复几个

上一章把所有文件读成功，已经排除了导入故障。假设购物车在启动时才发现依赖的服务不可用，它仍然会失败。此时库存新版已经开始工作，购物车旧版刚刚停掉，账单还没动。需要恢复的是哪几个？

在 `go` 目录运行

```sh
go run ./cmd/learn 370
go test -v ./_work -run '^Test370'
```

在 `_work/370_swapattempt.go` 补全 `AttemptSwaps`。先读[用例](../go/learn/370_swapattempt_test.go)，再对照[参考实现](../go/learn/370_swapattempt.go)。

## 留两张名单就看得清

写下三个实例 `stock, cart, bill`。每次停止旧版之前加入已移除名单，只有新版真正启动后才加入已启动名单。把失败点固定在购物车。

| 发生的动作 | 已移除旧版 | 已启动新版 |
| --- | --- | --- |
| 停库存 | stock | 空 |
| 开新库存 | stock | stock |
| 停购物车 | stock、cart | stock |
| 开新购物车失败 | stock、cart | stock |

恢复范围取第一份名单。只看启动成功的新版会漏掉刚刚启动失败的购物车。拿整份候选表恢复又会让账单的旧实例多启动一次。试着在阅读器把失败点分别放到第一位和最后一位。

## 原版逐项切换的顺序

原版 DSH 的 [`attempts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L668-L677) 已经收集了能导入的候选。进入切换循环，[`removed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L703-L717) 在删除插件之前记录旧对象，然后等待旧实例清理。[`reload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L718-L731) 才会尝试运行新版。失败后退出切换，跳过还没有移除的项。一个插件可能对应多个实例，原版还要等这一组实例的启动结果。

## 进阶实作　记录本次停止的准确范围

```sh
go run ./cmd/learn -deep 370
go test -overlay=./_deep370/overlay.json -v ./internal/plugin -run '^TestDeep370'
```

在 `_deep370/source_reload.go` 重建 [`installSources`](../go/internal/plugin/source_reload.go)，用[进阶测试](../go/internal/plugin/deep370_test.go)检查。

Go 直接使用候选切片的前缀。第 i 项失败时取 `candidates[:i+1]`。切片右边界不包含在结果里，少加一就会漏掉本项。测试先让第一项启动失败，核对第二项的停止函数从未执行。接着修好第一项，第二轮应能把两项都切换完成。

[TS 对照](../ts/plugin-hot.ts)用 `removed.push(next)` 累积同样的范围。只有全部成功才刷新文件记录。本章先确定交给恢复过程的输入，下一章再去掉已运行的新版并逐一启动旧版。

[369 新代码能加载再停旧库存](369-preparesource.md) ← [全书目录](README.md) → [371 回退时旧库存也起不来了](371-recoverbatch.md)
