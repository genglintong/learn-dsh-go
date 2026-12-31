# 393 迁移旧模板时保留用户的装配顺序

假设升级前的 `headless` 使用三个包，升级后只需要两个。某个开发者还在自定义配置里依赖中间那个包。若升级脚本见到 `web-app` 就删，所有人的应用都会受到影响。程序需要哪些证据，才能把一个列表认作当年出厂的那一份？

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 393
go test -v ./_work -run '^Test393'
```

打开 `_work/393_bundleorder.go`，补全 `MigrateBundles`。先读[测试输入和预期](../go/learn/393_bundleorder_test.go)，再核对[参考实现](../go/learn/393_bundleorder.go)。

## 把模板当成有序数据

这里的包指一组按顺序提供补丁的 bundle。它们往同一棵配置树写入，谁先谁后会影响后面的 ID 能否找到目标。练习省去了 `@deepseek-ai/dsh-` 前缀。

| 配置名 | 原列表 | 迁移后 |
| --- | --- | --- |
| headless | base，web-app，headless | base，headless |
| shop | base，web-app，headless | 保持原样 |
| headless | web-app，base，headless | 保持原样 |
| shop | base，retired，tax | base，tax |

1. 把旧顺序放进一个切片。只有配置名和 `slices.Equal` 同时命中，才返回新模板。不要排序，排序会抹去用户意图。
2. 单独处理退役项。用新切片顺序接收保留的元素，使调用者还能比较迁移前后。
3. 对输出再调用一次函数。相同输入第一次升级，第二次稳定，这叫幂等。对磁盘文件，它意味着不必在每次启动时重写同一个清单。

## 用反例检查实现

试着用 `selected[:0]` 过滤再追加。如果调用者还拿着原切片，底层数组已经改变，写盘前的比较可能漏掉变更。测试会修改返回值并回读源切片。使用独立结果后，原清单第一项仍是 `base`。

再把故障推迟一步。第一次启动 `sdk-minimal` 时传入只写了 `[` 的损坏补丁。进程退出码为 1，就能断定配置目录还是空的吗？在仓库根目录构建后，运行这两个检查。

```sh
node --test --test-name-pattern='initializes the profile before|SDK projection config' tests/contract.mjs
```

[启动器断言](../tests/cli-launcher.mjs)先检查 `profiles/sdk-minimal`。清单、工作区、配置、补丁四份文件已经生成，传入的损坏文件原样保留。再检查 `sessions` 和 `storages`，它们都没有出现。原版、Go、TS 的这条路径顺序相同。初始化模板先完成，解析用户补丁时才失败。回滚范围要跟着失败的那一步划定。另看[课程端缓存测试](../tests/sdk-projection-cache.mjs)，它还检查了课程不接纳的路径表达式和没有主目录的情况。

## 原版 DSH 怎样处理这一步

- [`PROFILE_TEMPLATES`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/official-bundles/src/bundles.ts#L10-L26)　比较 headless 和 sdk-minimal 的包列表，前者在基础层上叠加应用，后者由一个独立包提供配置。
- [`normalizeShippedProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L698-L707)　沿 installationOwned 追到有序列表比较，核对一次用户换序为什么足以让迁移提前返回原清单。
- [`dropRetiredBundles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L714-L720)　删去退役包后比较长度，观察第二次读取相同清单不会再次写盘，也不会重排用户保留的项目。

原版把精确旧序列的升级和退役包清理放在两个步骤。课程 `normalize` 处理固定版本的一组旧序列和三个退役包，保留其余名字与次序。`readManifest` 和 TS 的 `prepareProfile` 只在列表有变化时写回清单。小练习用一个 `retired` 代表退役集合。

## 进阶实作　迁移旧模板时保留用户的装配顺序

```sh
go run ./cmd/learn -deep 393
go test -overlay=./_deep393/overlay.json -v ./internal/launcher -run '^TestDeep393'
```

编辑 `_deep393/profile.go` 中的 `normalize`。用[进阶断言](../go/internal/launcher/deep393_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/profile.go)和 [TypeScript 的 `normalize`](../ts/launcher-profile.ts)分别追踪同一个输入。

在进阶测试中把合法旧序列末尾再加一个 `quote`。即使前三项完全相同，也不能套用两项模板。随后把这个自定义包替换成退役包，先说出这一遍会走哪条分支，再读原版的调用顺序。

[392 把配置名限制在一层目录内](392-profileleaf.md) ← [全书目录](README.md) → [394 目录替换失败后谁能恢复旧版本](394-swapback.md)
