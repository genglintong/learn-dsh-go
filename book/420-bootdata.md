# 420 检查过的值为什么不能等到启动时再读

第一次检查 `write=false`，真正启动时又从同一路径读到 `write=true`。两次打开的是同名文件，内容却不一定属于同一轮。这个问题在文件同步、编辑器原子保存和包更新时都能遇到。

本章只处理已经读完的包。实验里用一个 Go 的 map 代替易变的文件，让一次写入精确发生在检查与使用之间。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 420
go test -v ./_work -run '^Test420'
```

打开 `_work/420_bootdata.go`，补全 `SnapshotTool`。先读[测试输入和预期](../go/learn/420_bootdata_test.go)，再核对[参考实现](../go/learn/420_bootdata.go)。

## 先确认类型，再交付一份独立数据

输入是 `{"id":"tool-fs","config":{"read":true,"write":false}}`。Go 的 `any` 表示值的具体类型还没有确定。读 JSON 得到的 `false`、`"false"`、`null` 分别是布尔、字符串和空值。

1. 检查目标和外层字段数量。若多出 `insert`，本次修改就要求创建新条目，超出这个函数的职责。
2. 用带第二返回值的类型断言读取配置。`flag, ok := value.(bool)` 中的 `ok` 是类型是否正确，`flag` 才是读到的开关。所以 `false, true` 代表完全有效的输入。
3. 新建 `map[string]bool`。只接受练习中支持的 `read` 和 `write`，逐项复制。只要有一项非法就丢弃整份候选值。
4. 在原 map 中写入 `source["write"] = true`。观察保存的副本仍为 `false`。下一次执行 `SnapshotTool` 才能接受后来的输入。

本例的叶子都是布尔值，按项复制就已足够。真实配置还有数组和嵌套对象。运行时会先过滤结构和输入类型，再对分离的配置树做组合。

## 用反例检查实现

拿掉类型断言的 `ok` 检查。类型错误和显式关闭现在都会得到布尔零值，测试中的字符串分支就可能蒙混过关。再试一次只拷贝最外层的 map，修改内部对象，观察旧引用怎样跟着改变。

还有一道独立的边界。`!!js` 是原版可表示的表达式标签，课程检查器能显示它。能够显示表达式不能推出启动器应该执行它。下一章先确定变更是否生效，第 422 章再核对唯一支持的存储目录引用。

## 原版 DSH 怎样处理这一步

- [`parsePatchList`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L590-L605)　原版先验证补丁列表和每一项，课程再限定可接受的数据形状。哪些字段会要求新增运行时代码？
- [`readBundlePatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-context.ts#L63-L66)　找出携带 initialProfile 与省略它时的两条取值路径，判断什么时候允许重新读取磁盘。
- [`readProfilePatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-context.ts#L75-L85)　原版克隆将要组合的补丁。把源值从 false 改为 true，再检查已经交给启动器的值会不会跟着改变。

原版 `readBundlePatches` 收到 `initialProfile` 时直接取其中的层，缺席时才重新加载。`readProfilePatches` 再把组合输入克隆出来。课程在 `Start.Changes` 中交付已经读取和检查过的差异，SDK 无需重新打开插件文件。这里保证的是**接纳后到挂载之间**沿用同一份包数据，多份文件在读取期间没有跨目录事务。用户指定的覆盖文件另有自己的读取顺序。

原版可以通过运行时解析新插件。Go 和 TS 课程端在启动时只处理受支持的现有条目，包含新模块的包仍可以做静态检查，无法据此运行任意 JavaScript。

## 进阶实作　检查过的值为什么不能等到启动时再读

```sh
go run ./cmd/learn -deep 420
go test -overlay=./_deep420/overlay.json -v ./internal/launcher -run '^TestDeep420'
```

编辑 `_deep420/runtime.go` 中的 `dataPatch`。检查[进阶断言](../go/internal/launcher/deep420_test.go)，再对照 [Go 运行时](../go/internal/launcher/runtime.go)和 [TypeScript 的 `dataPatch`](../ts/launcher-runtime.ts)。

小练习只认两个开关。进阶任务中的 `dataPatch` 先检查外层形状，并借助 `literal` 递归检查内部。具体字段再交给各模块。把测试里的 `__jsExpr` 藏到数组下一层，确认检查仍会失败。第 419 章的真实文件覆盖断言负责检查快照的寿命。

[419 两份补丁坏了一份，前一份算不算数](419-wholelayer.md) ← [全书目录](README.md) → [421 为什么不能把外部补丁统一放到最后](421-slotdelta.md)
