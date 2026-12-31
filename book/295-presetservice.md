# 295 两套预设都叫库存服务会串吗

货架和礼品都需要名为 `stock` 的服务。前一组库存是 7，后一组是 3。如果插件注册到一个全局字典，后启动的一组会改变前一组读出的结果。这类问题在分别运行两个插件时很难发现。

在 `go` 目录运行

```sh
go run ./cmd/learn 295
go test -v ./_work -run '^Test295'
```

在 `_work/295_presetservice.go` 补全 `AddService`。先读[用例](../go/learn/295_presetservice_test.go)，再对照[参考实现](../go/learn/295_presetservice.go)。

## 先找出谁拥有这个值

在纸上画根节点，再画两条从根分出的线，分别标 `store` 和 `gift`。**作用域**就是一次查找能看见的那部分注册结果。给两组各建一张局部表，同时保留一个空的根表。

1. 没有声明隔离时，尝试写入 `stock=7`。本章的工厂拒绝挂入，三张表都不应改变。
2. 为货架声明隔离，在它的表里写入 7。为礼品做同样的事，写入 3。
3. 再在货架里写入 9。这次隔离声明正确，但名称已经占用。拒绝后仍然读到 7。

把原来的 7 换成空串试一次。Go 的 `value, exists := table[key]` 里第二个返回值才说明键是否存在。只看第一个值，合法的空字符串就成了重复写入的漏洞。

## 进阶实作　阻止服务外泄和局部重名

```sh
go run ./cmd/learn -deep 295
go test -overlay=./_deep295/overlay.json -v ./internal/preset -run '^TestDeep295'
```

在 `_deep295/registry.go` 重建 [`start`](../go/internal/preset/registry.go)，用[进阶测试](../go/internal/preset/deep295_test.go)检查。

## 启动过的对象由谁清理

原版 DSH 先把插件挂进树。[`leakedServices`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/mount.ts#L69-L82) 追踪服务创建者是否处在这棵树里，再检查它占用的键是否也是根隔离域的键。[`serviceForMount`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/mount.ts#L98-L111) 只返回本次挂载内部的同名实现。[`mountPreset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/mount.ts#L204-L215) 在返回挂载结果之前汇总检查。

Go 和 [TypeScript 的 Generation](../ts/preset.ts)把隔离要求放到每个工厂返回贡献的时刻。进阶用例让工厂连续启动三次，两次被拒。为什么最后清理回调仍应执行三次？因为工厂在交出服务之前就可能已经申请了资源。先记下释放方法，再决定是否接纳它，才能完整退回失败的挂载。

[294 指定一个失效的预设能退回默认吗](294-presetchoice.md) ← [全书目录](README.md) → [296 读库存的插件先写了怎么办](296-presetready.md)
