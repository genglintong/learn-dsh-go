# 421 为什么不能把外部补丁统一放到最后

把“只开放 read”写入一个额外配置包。同一份文件，放到 `base` 后面能生效，移到 `base` 之前就恢复了全部文件工具。文件没有变，原版也没有在启动后偷偷改回配置。差异来自目标出现的时刻。

这一次保留完整顺序。第 418 章筛出来的内置列表只用于识别宿主。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 421
go test -v ./_work -run '^Test421'
```

打开 `_work/421_slotdelta.go`，补全 `SlotDelta`。先读[测试输入和预期](../go/learn/421_slotdelta_test.go)，再核对[参考实现](../go/learn/421_slotdelta.go)。

## 让两个观察者走过同一列输入

一个观察者只看内置层，另一个看完整列表。用 `all`、`read` 和 `default` 分别简写三份完整配置。练习中的 `Create` 表示内置层在这里创建一个叫 `fs` 的目标，`Name` 表示修改时声称的目标名。

| 步骤 | 已经存在的目标 | 只看内置层 | 看完整列表 |
| --- | --- | --- | --- |
| 库存包先改成 read | 无 | 无 | 无，跳过 |
| 内置层创建 fs | fs | all | all |
| 促销包指定 fs 并改成 read | fs | all | read |
| 收银包声称目标名为 other | fs | all | read，名字不符 |
| 后续内置层把配置重设为 default | fs | default | default |

1. 维护 `target`。只有在真正遇到创建行以后，后面的修改才能生效。错误的名字也要在写入前过滤。
2. 一条内置修改会同时影响两位观察者。外部修改只能改变完整列表那一位的结果。
3. 先用表的前四行运行，得到 `all`、`read`、`true`。再加第五行，得到 `default`、`default`、`false`。最后一个布尔值说明是否还要给课程运行时交付改变。

这解释了为什么课程需要比较两棵树。Go 的单次任务已经有自己的内置默认配置。若把所有外部补丁移到它后面重放，第一行本应被跳过的修改也会生效。若只记“发生过修改”，第五行又会交付一份已经过期的值。

## 用反例检查实现

在 `steps` 遍历之前偷偷先把 `target` 初始化成 `fs`，第一个修改会提前命中。接着试试把所有非内置修改收集起来，最后再执行。用“先改后建”和“后层覆盖”各跑一次，观察这两种写法的中间状态和最终输出有什么不同。

分辨两个错误需要中间证据。前者即使最后被覆盖，也会漏掉一次目标缺失警告。进阶断言把警告数量和最终变更一起核对。

## 原版 DSH 怎样处理这一步

- [`readProfilePatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-context.ts#L74-L81)　跟踪四组补丁的输入顺序。若某一层修改的目标还没有被创建，这条修改会一直等待吗？
- [`composeEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L857-L864)　跟进 applyEntryPatches 的调用，区分 id 查找与 name 断言，再看传入的警告如何被收集。
- [`snapshot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L683-L694)　原版导出会对不同长度的补丁前缀做快照。课程启动还会分别计算内置树和完整树，用来提取有效改动。

原版 `composeEntries` 把有序补丁展平并交给 `applyEntryPatches`。实际启动沿原顺序构造配置树。导出功能还会对不同长度的前缀取快照，追踪每个条目如何变化。读者可以回到[第 398 章](398-changeset.md)检查同值写入。

本课的两棵树是适配已有 Go 和 TS 宿主的做法。两端分别比较内置组合和完整组合，再把有效改变送给已实现的模块。按位置比较成立的前提是外部修改不能插入、重排或替换组结构。上一章就是在保护这项前提。

## 进阶实作　为什么不能把外部补丁统一放到最后

```sh
go run ./cmd/learn -deep 421
go test -overlay=./_deep421/overlay.json -v ./internal/launcher -run '^TestDeep421'
```

编辑 `_deep421/runtime.go` 中的 `runtimeChanges`。检查[进阶断言](../go/internal/launcher/deep421_test.go)，再对照 [Go 运行时](../go/internal/launcher/runtime.go)和 [TypeScript 的 `runtimeChanges`](../ts/launcher-runtime.ts)。

从 `runtimeChanges` 进入 `profile.Compose`，对比两个 `[][]Row`。Go 里的 `[][]Row` 就是按层排列的一组组补丁。把进阶测试的 `valid` 和 `reset` 调换一下，在手算之前先不要运行，写下警告数和最终修改再核对。

[420 检查过的值为什么不能等到启动时再读](420-bootdata.md) ← [全书目录](README.md) → [422 同一份会话为什么两种模板要改不同的行](422-fixedhome.md)
