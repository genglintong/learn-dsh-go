# 203 提示只改一段，重开后怎么接上

## 看懂一次只传变化的提示

把模型每次都需要遵守的指令想象成一组有名字的段。第一次有两段，`price=7` 和 `tax=1`。第二次只发来 `price=8`。若简单地把当前内容整组替换，税率会丢。若一味追加，模型会同时看到两个单价。

在 `go` 目录运行

```sh
go run ./cmd/learn 203
go test -v ./_work -run '^Test203'
```

在 `_work/203_sectionstate.go` 补全 `SectionUpdate`。先读[用例](../go/learn/203_sectionstate_test.go)，再对照[参考实现](../go/learn/203_sectionstate.go)。

先复制旧切片，按名称查找。找到同名段就原位覆盖，找不到才追加。设置撤下标志试一次，剩下的应只有 `tax=1`。再试一次完整重置。这次清空旧段后应用新输入，剩下的只有 `price=8`。保留一份更新前的切片检查，它仍应是 7。

## 从消息取正文时容易错在哪里

[进阶用例](../go/cmd/dsh/deep203_test.go) 把两个正文块设成 7 和 8。段描述的 `contentIndex` 由 0 改到 1，让同一个名称取得第二块。另一个字段 `order` 用来描述段的顺序，把它当成内容下标会越界。撤下时甚至可以没有相应正文，应先认出撤下动作。

## 进阶实作　从事件还原提示段

```sh
go run ./cmd/learn -deep 203
go test -overlay=./_deep203/overlay.json -v ./cmd/dsh -run '^TestDeep203'
```

在 `_deep203/sdk_projection_units.go` 重建 [`foldSections`](../go/cmd/dsh/sdk_projection_units.go)，用[进阶测试](../go/cmd/dsh/deep203_test.go)检查。

压缩又加了一个状态。生成摘要以后，旧提示与新表面可能不再匹配。这里先设置 `needsRebuild`，让后续完整重建清掉这个标志。没有段描述的旧消息会使我们丢开原表。带空段数组、且没有要求重置的消息则保持原表。

## 原版 DSH 先看段的动作

[`textAt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/projection.ts#L33-L36) 按内容下标找文本。[`apply`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/projection.ts#L38-L63) 用按名称索引的有序表累积变化，单独处理压缩、撤下与重置。[`sectionAdmissionsDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/projection.ts#L67-L73) 把算法注册为第 4 版内部状态。[TS 的 sections](../ts/sdk-projection-cache.ts) 用 `Map` 维持顺序，Go 在切片中寻找相同的名字。

重启时也要查已有段的内部类型。把某段名称改成数组，外层 JSON 仍然合法，单元校验应当失败并触发[第 199 章的重建](199-poisonrow.md)。这也是缓存可能保留系统文本的原因。

[202 重开后再报一次用量，账单加多少](202-retrybill.md) ← [全书目录](README.md) → [204 一连来了十条消息，何时才写盘](204-cacheclock.md)
