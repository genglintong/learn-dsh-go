# 398 给真正改过价格的层留下证据

调价员说自己连续提交了三份有效文件。最终导出的来源里却只有两条改写记录。先别怀疑漏读，试着把“文件被处理过”和“这一层结束时价格变了”各存一列。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 398
go test -v ./_work -run '^Test398'
```

打开 `_work/398_changeset.go`，补全 `TracePrice`。先读[测试输入和预期](../go/learn/398_changeset_test.go)，再核对[参考实现](../go/learn/398_changeset.go)。

## 按层做差，不按写入次数计数

从店铺的 7 元出发，给 `TracePrice` 传入三个 `[]int`。一个切片代表一个文件，切片里的每个整数是一条修改。`...[]int` 允许传任意多个文件。

| 层号 | 进入时 | 本层操作 | 离开时 | 记入改写者 |
| --- | --- | --- | --- | --- |
| 1 | 7 | 写 9 | 9 | 是 |
| 2 | 9 | 再写 9 | 9 | 否 |
| 3 | 9 | 写 12 | 12 | 是 |

1. 在外层循环保存 `before`。内层循环执行同一个文件的每一项修改，先不写历史。
2. 在内层循环结束后比较结果。把 `7 → 12 → 7` 放在一个文件和两个文件里，前者没有净变化，后者产生两次变化。
3. 用 `i+1` 记录实验的层号。运行时换成文件名或包名，读者才能反查来源。

## 用反例检查实现

整数赋值会复制数值，Go 的 map 赋值却只复制引用。若写成 `previous := entries`，下一次修改组内商品时，两份切片看见的都是新值。进阶测试故意原地改组内价格，要求父行追加来源。改用不再随对象变化的快照，才会得到两份历史。

## 原版 DSH 怎样处理这一步

- [`applyEntryPatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L676-L688)　看原版先跑完整列表再为每个前缀建立副本。组配置里的数组可能被后续插入修改，直接复用会污染旧快照。
- [`snapshot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L694-L707)　把两次写入放到同一个文件里，观察前缀只增加一层，层内中间值不会产生两条来源说明。
- [`patchedBy`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L706-L716)　沿着顶层下标比较序列化结果，看到原版如何区分新插入、已有行变化以及同值覆盖三种情况。

原版预先处理匿名子项，随后按每个前缀重新装配，比较顶层行的 `JSON.stringify`。Go 在 `profile.Observe` 的层末回调里对每一行编码，TS 保存结构化副本按内容比较。三端共享固定输入的变化结果。只有键顺序发生变化时，原版的字符串比较可能记录一次改写，课程按对象内容判断。匿名子项自动生成身份的全部行为也未复刻。

## 进阶实作　给真正改过价格的层留下证据

```sh
go run ./cmd/learn -deep 398
go test -overlay=./_deep398/overlay.json -v ./internal/launcher -run '^TestDeep398'
```

编辑 `_deep398/dump.go` 中的 `track`。用[进阶断言](../go/internal/launcher/deep398_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/dump.go)和 [TypeScript 的 `track`](../ts/launcher-dump.ts)分别追踪同一个输入。

在[价格实验的 Go 测试](../go/internal/launcher/shop_test.go)里交换最后两份文件。两次都出现过 9 元，只有从 12 改回 9 的那次要列出 `same.yml`。再尝试在 `Compose` 返回后修改结果，确认最初调用者的补丁没有被污染。

[397 相对插件路径到底从哪里开始算](397-pluginurl.md) ← [全书目录](README.md) → [399 把来源写进 YAML 又不打乱插件顺序](399-originruns.md)
