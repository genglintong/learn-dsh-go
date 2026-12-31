# 367 同名包换目录为何要求重启

同一个库存包从目录 one 换到了目录 two。版本号可以保持不变。运行中的对象可能还握着 one 的模块，新的解析却把相同名字交给 two。先检查是否可以发布这张新表，再考虑切换实例。

在 `go` 目录运行

```sh
go run ./cmd/learn 367
go test -v ./_work -run '^Test367'
```

在 `_work/367_mappedmove.go` 补全 `MovedBundle`。先读[用例](../go/learn/367_mappedmove_test.go)，再对照[参考实现](../go/learn/367_mappedmove.go)。

## 对比三次只动一列的编辑

先把旧表写成 `stock → one`。尝试下面三份候选表，观察哪些键同时出现在前后两份表中。

| 候选 | 保留了 stock 吗 | 需要报告什么 |
| --- | --- | --- |
| stock → one | 是 | 继续核对源码变化 |
| cart → two | 否 | 继续处理库存移除与新增购物车 |
| stock → two | 是 | package-moved |

先检查旧表是否有这个名字，再比较目录。只比较两份表是否相同，会把正常的安装和卸载也变成必须重启。相同位置换了内容则交给前面的文件比较来识别。

## 原版为什么需要一份可重新计算的解析表

原版 DSH 只有在解析对象记得自己的计算输入时才会执行 [`computeLatestResolution`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L363-L370)。[`publish`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L492-L498) 对照新旧表，发现映射不同才交给包服务。服务拒绝某些变化后，[`ResolutionRestartRequired`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L391-L400) 把原因变成管理操作能理解的 `package-moved`。对于已经先停掉的旧行，应用层还有恢复过程。

## 进阶实作　在停止旧条目之前检查目录

```sh
go run ./cmd/learn -deep 367
go test -overlay=./_deep367/overlay.json -v ./internal/plugin -run '^TestDeep367'
```

在 `_deep367/hot.go` 重建 [`resolution`](../go/internal/plugin/hot.go)，用[进阶测试](../go/internal/plugin/deep367_test.go)检查。

Go 的进阶测试把临时包从本层安装目录移至上层，接连刷新两次。两次都要提示重启，原来的实例没有停过。把目录放回原位，刷新应恢复正常。

对照 [TS 解析检查](../ts/plugin-hot.ts)与[原版实验](../tests/plugin-hmr-peer.mjs)。原版实验特意保留旧目录，注入一张会把同名包指向新位置的候选表，让真正的原版包服务决定是否接受。若只搬文件却没有接上该服务，走到的可能是丢失源文件后的重新加载。两种实验都动了目录，能证明的行为不同。

原版解析器还判断安装范围、声明方和链接根等。课堂目前只推演选中并能解析的同名包真实目录发生变化这一支。

[366 替换源码为什么要重新读包清单](366-manifestwalk.md) ← [全书目录](README.md) → [368 配置一样为什么有时必须再跑一次](368-profilestamp.md)
