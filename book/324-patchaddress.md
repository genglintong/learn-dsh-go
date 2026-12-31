# 324 看到实例编号就能关掉它吗

管理页上有个开关，显示编号是 `include:price`。直接拿它改 YAML，文件保存成功，实际价格工具却没有变化。打开上章的声明表，局部编号是 `price`。加载器为避免实例冲突加了前缀，而用户的补丁使用局部编号。

把前缀切掉看起来能解决问题。现在换一棵树，两个容器里各有一行 `price`，切完以后该改哪一行？

在 `go` 目录运行

```sh
go run ./cmd/learn 324
go test -v ./_work -run '^Test324'
```

在 `_work/324_patchaddress.go` 补全 `PatchPermission`。先读[用例](../go/learn/324_patchaddress_test.go)，再对照[参考实现](../go/learn/324_patchaddress.go)。

## 让服务交出可写的依据

按以下顺序想。即使满足后面的条件，前一步拒绝过的行也不能重新放行。

1. 这是不是管理连接本身或受保护组件？关闭它会让用户失去管理入口，直接返回保护。
2. 以运行条目携带的局部编号查合成配置。零个或多个候选都不能证明唯一。
3. 核对模块名和父容器。只给正确模块且直接挂在约定容器下的条目发放写入地址。

把候选数量从一改成二。页面应保留可读的条目和不能操作的原因，不能碰巧选第一条。

## 进阶实作　证明补丁能唯一命中实例

```sh
go run ./cmd/learn -deep 324
go test -overlay=./_deep324/overlay.json -v ./internal/plugin -run '^TestDeep324'
```

在 `_deep324/inventory.go` 重建 [`AddressEntries`](../go/internal/plugin/inventory.go)，用[进阶测试](../go/internal/plugin/deep324_test.go)检查。

## 把读写资格分成两个结果

进阶题给了三个实例。`a` 能写，`b` 的模块名不符，热更新模块要保护。复制原切片再为每一项写入 `PatchID` 或 `ReadOnlyReason`。测试最后会回头检查调用者原来的第一项，不能给它偷偷填上地址。

原版 DSH 的 [`listPlugins`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L490-L496) 同时使用运行清单、加载器选项和合成配置。[`PROTECTED_PLUGINS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/official-bundles/src/plugin-manager.ts#L8-L18) 列出了管理与恢复要依赖的模块，另外还会保护当前管理器的持有者。跟进 [`readOnlyReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L497-L504)，比较输入冲突与管理保护的返回值。对照 [TS 的 addressEntries](../ts/plugin-inventory.ts)。Go 和 TS 的配置实验都用受控的条目快照，原版直接从 Cordis 取活动条目，写入前仍要重新查一次。

[323 这条配置是插件自己创建的吗](323-bundlerows.md) ← [全书目录](README.md) → [325 把开关拨回去为什么少了一行](325-togglepatch.md)
