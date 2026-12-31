# 338 为什么取最后一个查询结果

上一章的库存插件已经在本机。轮到一台新电脑，管理员只记得包名，想在安装前看一眼它到底能干什么。先给它发一条查询，要求返回名称、版本、描述和插件声明。你可能会收到两种形状。

```json
{"name":"fruit","version":"1.2.0"}
```

```json
[{"name":"fruit","version":"1.0.0"},{"name":"fruit","version":"1.2.0"}]
```

在 `go` 目录运行

```sh
go run ./cmd/learn 338
go test -v ./_work -run '^Test338'
```

在 `_work/338_lookupanswer.go` 补全 `LastAnswer`。先读[用例](../go/learn/338_lookupanswer_test.go)，再对照[参考实现](../go/learn/338_lookupanswer.go)。

## 先确认这次回答的形状

第一种可以直接拿来读。第二种来自一次范围查询，客户端把匹配的对象依次放进数组。小实验用版本字符串代替对象。先把空列表拦下，再取最后一个元素。试着把两项顺序颠倒，最后一项就变成了 1.0.0。此处的目标是遵循查询协议，稍后展示升级列表时才要自行排序。

再把数组换成 `[{"version":"1.0.0"},null]`。如果从后往前挑第一个能认出的对象，前一版会在最新一项无效时被悄悄拿来使用。进阶题要求尾项无效就返回空。

## 进阶实作　从结构化答复中提取候选对象

```sh
go run ./cmd/learn -deep 338
go test -overlay=./_deep338/overlay.json -v ./internal/plugin -run '^TestDeep338'
```

在 `_deep338/package_lookup.go` 重建 [`item`](../go/internal/plugin/package_lookup.go)，用[进阶测试](../go/internal/plugin/deep338_test.go)检查。

## 原版 DSH 怎么把失败和空答复分开

[`viewProfilePackage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L680-L687) 启动包管理器，通过参数列表单独传入包名和字段，标准输出交给 JSON 解析，标准错误用于故障归类。[`askRegistries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L935-L945) 先看进程结果，再判断文本能否解析。拿到 [`latest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L685-L691) 后还要检查包里是否真的声明了插件。

跟着 [Go 的 Inspect](../go/internal/plugin/package_lookup.go) 找到实际调用。已安装的包在远程查询前被排除，本地目录会读取自己的清单，Git 和压缩包的 `bundle` 暂时为 `null`，表示此时还不能确认。对照 [TS 的 lastObject](../ts/plugin-package-lookup.ts) 和[三方用例](../tests/plugin-package-peer.mjs)的 `Inspect`、`Origins`、`Lookup`。用例通过受控子进程提供数据，不会向公网查包。

[337 重启前后模型看到的插件一样吗](337-pluginround.md) ← [全书目录](README.md) → [339 三个版本同时返回如何保持顺序](339-versionqueue.md)
