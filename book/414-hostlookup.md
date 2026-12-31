# 414 为什么先找到一个普通包就不再找插件

本地插件叫 `fresh`。它的 `package.json` 里明明写了 `dsh.bundle.patch`，安装也成功了，原版却提示这只是普通依赖。将目录、文件内容和版本保持不变，只换成不重名的包名后，插件又能启用。谁在更早的位置接住了这个名字？

这是这组课程对照原版时实际遇到的差异。固定发行包在本次 pnpm 布局里能先找到一个同名的普通依赖。不同安装方式形成的依赖树可能不同，所以练习自己构造两处查找位置。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 414
go test -v ./_work -run '^Test414'
```

打开 `_work/414_hostlookup.go`，补全 `HostSources`。先读[测试输入和预期](../go/learn/414_hostlookup_test.go)，再核对[参考实现](../go/learn/414_hostlookup.go)。

## 先决定命中了哪个包，再问它是不是插件

在 Go 的 `map[string]bool` 中，`false` 可以表达两种完全不同的状态。利用 `value, found := table[root]` 才能分开它们。

| 安装位置 host | 本地位置 shop | 实际访问次序 | 选择结果 |
| --- | --- | --- | --- |
| 普通包 | 有插件声明 | host | 命中普通包，不启用 |
| 只有空目录 | 有插件声明 | host、shop | 本地插件 |
| 有插件声明 | 有插件声明 | host | 安装位置的插件 |

1. 写出候选列表。先检查宿主的依赖查找位置，最后才轮到具体店铺。
2. 让 `lookup` 返回两个布尔值。第一个表示目录下存在包清单，第二个表示该清单有插件补丁。
3. 第一个值为真就结束查找。第二个值只用来判断这个已选中的包能否提供配置层。空目录缺少清单，还不能算命中。

真实 pnpm 安装可能包含虚拟存储和符号链接。要先确认应用的真实安装位置，再按距离枚举候选。一个路径字符串里有 `node_modules` 并不足以说明最终读取的文件属于它。

## 用反例检查实现

把停止条件换成 `found && bundle`。实验的第一行会错误地回落到 shop。反方向只判断目录存在，第二行又会失败。运行 `TestDeep414HostLookup` 时，在上层包中只移除清单、保留目录，核对它会继续找到本地包。再放一份位于安装范围外的同名包，课程不会读取它。

## 原版 DSH 怎样处理这一步

- [`resolveBundleDir`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L753-L765)　交换安装目录和配置目录的查询顺序，推导同一个包名会不会得到另一份插件定义。
- [`packageDirFromAnchor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L731-L739)　分清只剩空目录和存在普通包清单的两种状态，确定哪个状态还会继续寻找同名包。
- [`bundleManifest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L81-L85)　看普通依赖的清单被怎样识别，找出为何没有补丁声明也不会重新回到目录查找循环。

原版用 Node 的 `createRequire(anchor).resolve.paths` 取得候选位置，先安装、后配置。课程默认使用六个随仓库提供的配置层，可以通过宿主参数 `DSH_LESSON_INSTALL_ANCHOR` 指定可信应用的绝对 `package.json` 路径。Go 和 TypeScript 只在该安装范围内查找，不读取任意祖先目录或全局搜索路径。课程只读取数据，不导入目标包的 JavaScript。普通包优先命中的结论来自本次安装布局，不是对所有名为 fresh 的包做特殊处理。

## 进阶实作　为什么先找到一个普通包就不再找插件

```sh
go run ./cmd/learn -deep 414
go test -overlay=./_deep414/overlay.json -v ./internal/plugin -run '^TestDeep414'
```

编辑 `_deep414/installation.go` 中的 `installationRoots`。检查[进阶断言](../go/internal/plugin/deep414_test.go)，再对照 [Go 运行时](../go/internal/plugin/installation.go)和 [TypeScript 的 `installationRoots`](../ts/plugin-inventory.ts)。

在[离线实验](../docs/labs/plugin-command.md)中给同一家店做两次默认导出，第二次加上安装入口。保持店铺的 `package.json` 不动，只改变上层的清单，比较两次结果。要解释两次差异，记下“查过哪些位置”和“最终选中哪一份清单”，单看本地 `node_modules` 还不够。

[413 诊断只留四字节为什么终端能看到整段](413-livetail.md) ← [全书目录](README.md) → [415 安装成功后谁决定插件的启用顺序](415-layerselect.md)
