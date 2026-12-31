# 322 为什么没装的包也会出现在列表里

给库存助手加了一个新功能，管理员打开列表，看到了从来没有装过的插件。另一个工具明明写在配置里，电脑上却找不到它的文件。先别急着删掉这两行。列表也是修复入口，少了它们，用户从哪里取消错误的选择？

先分清两个词。一个**包**可以一次带来多项功能，每项功能可能在运行时产生一个**实例**。这一章先回答列表里有哪些包，下一章再问包贡献了哪些实例。

在 `go` 目录运行

```sh
go run ./cmd/learn 322
go test -v ./_work -run '^Test322'
```

在 `_work/322_bundlecatalog.go` 补全 `CatalogOrder`。先读[用例](../go/learn/322_bundlecatalog_test.go)，再对照[参考实现](../go/learn/322_bundlecatalog.go)。

## 拿三张清单走一遍

| 读到哪里 | 原始顺序 | 追加后 |
| --- | --- | --- |
| 配置里选中的包 | core，extra | core，extra |
| 当前配置声明的依赖 | extra，stock | core，extra，stock |
| 应用随附的依赖 | core，stock | core，extra，stock |

用一张 `map[string]bool` 记住出现过的名称，再用一个切片记下第一次遇到它们的顺序。可以把上面三行写成双重循环。试着直接遍历最后的 map 返回名字，多运行几次。Go 不保证这种遍历顺序，读者刷新列表时位置就可能改变。

把选中项换成只有 `old`，依赖清空。即使它已经损坏也应该列出。记住这里找的是候选名称，判断可用性还要读包清单。

## 进阶实作　合并四个来源并保留首见顺序

```sh
go run ./cmd/learn -deep 322
go test -overlay=./_deep322/overlay.json -v ./internal/plugin -run '^TestDeep322'
```

在 `_deep322/listing.go` 重建 [`CatalogNames`](../go/internal/plugin/listing.go)，用[进阶测试](../go/internal/plugin/deep322_test.go)检查。

## 原版 DSH 还拿了第四张表

[`readBundles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L530-L540) 里还有官方按需目录。Go 进阶题把输入改成可变参数，先对四个列表做保序去重，再看 [listing](../go/internal/plugin/listing.go) 怎样逐个回查。对照 [TS 的 Inventory](../ts/plugin-inventory.ts)，找到其有序集合，再跟到读取清单失败的分支。

[`installed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L544-L550) 来自配置的依赖字段。有人在选择里手填了一个名字，`enabled` 可以为真，`installed` 却为假。读到 [`removable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L570-L574) 时把同一个包同时放进配置依赖和随附依赖。宿主自身需要它，管理器不能按照用户私有包来卸载。进阶测试还验证了随附目录在两个实验包之后，空目录不会意外吞掉那两个包。

[321 点击批准前另一人改了策略怎么办](321-builddecision.md) ← [全书目录](README.md) → [323 这条配置是插件自己创建的吗](323-bundlerows.md)
