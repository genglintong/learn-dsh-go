# 323 这条配置是插件自己创建的吗

在库存插件的详情里有两条信息，一条是它提供了库存查询，另一条是它更改了原有价格工具的设置。它们都提到工具编号。只要在补丁里搜到编号就把它算成新增工具，会把原有的价格工具也算在库存插件头上。

在 `go` 目录运行

```sh
go run ./cmd/learn 323
go test -v ./_work -run '^Test323'
```

在 `_work/323_bundlerows.go` 补全 `ForeignRows`。先读[用例](../go/learn/323_bundlerows_test.go)，再对照[参考实现](../go/learn/323_bundlerows.go)。

## 先别急着给第一行归类

把补丁缩成三个动作，依次是修改 `stock`、插入 `stock`、修改 `base`。

1. 第一遍只记录插入的编号，读到最后得到集合 `{stock}`。
2. 第二遍重看第一行，已经知道这个包自己声明了 `stock`。跳过这行，再跳过插入项。
3. 只剩 `base` 属于改动别人的配置。把它放进输出，也放进见过的集合。再追加一次修改 `base`，清单仍只有一个名字。

这里算的是归属关系。实际按顺序合成补丁时，插入前的那次修改是否命中，需要另看合成器。不要拿这个练习的结果推断最终开关。

## 进阶实作　展开分组并连接实际实例

```sh
go run ./cmd/learn -deep 323
go test -overlay=./_deep323/overlay.json -v ./internal/plugin -run '^TestDeep323'
```

在 `_deep323/inventory.go` 重建 [`DeclaredRows`](../go/internal/plugin/inventory.go)，用[进阶测试](../go/internal/plugin/deep323_test.go)检查。

## 回到真实的分组

打开进阶用例。`shelf` 是容器，里面的 `price` 是模块 `stock` 的声明行。加载器给了它运行编号 `include:price`。你要同时保留局部编号、模块名称和运行编号。第一遍只取插入项，合成后展开分组并跳过容器。第二遍对照所有补丁，最终只留下外部编号 `old`。

原版 DSH 的 [`declaredRows`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1229-L1241) 先从加载器提取实际条目。[`flatten`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1245-L1253) 在合成插入项后取出有效行，并尽量为它们补上运行编号及元数据。[`overrides`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1255-L1258) 再回答改动了谁。对照 [TS 的 declaredRows](../ts/plugin-inventory.ts)，把进阶测试里的活动条目换成空列表。应当仍能列出插件声明的功能，只是不能再填入运行编号。课程不需要执行插件代码就能建立这张声明表。

[322 为什么没装的包也会出现在列表里](322-bundlecatalog.md) ← [全书目录](README.md) → [324 看到实例编号就能关掉它吗](324-patchaddress.md)
