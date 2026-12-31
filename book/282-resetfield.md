# 282 撤销一个字段和移走一个元素

上章会写下标了。现在给界面加一个“撤销”按钮。蓝色主题被改成了绿色，按一下应恢复蓝色。第一只盒子被用户删掉了，会不会又从继承层里冒出来？

在 `go` 目录运行

```sh
go run ./cmd/learn 282
go test -v ./_work -run '^Test282'
```

在 `_work/282_resetfield.go` 补全 `ResetField`。先读[用例](../go/learn/282_resetfield_test.go)，再对照[参考实现](../go/learn/282_resetfield.go)。

## 先找动作的直接父级

小练习用切片展示撤销后的顺序。切到对象模式时，把两个位置想成两个有名字的属性。第一个位置有继承值“蓝”，覆盖“绿”被取消后回到“蓝”。第二个属性若原来就没有值，取消它会让这个键消失。

再换到数组模式。第一项被移走时，第二项移动到下标 0。即便继承层也放过第一只盒子，删除的意图仍然是让数组少一个元素。`slices.Delete` 会改动底层数组，先复制切片才能保留撤销前的证据。

## 进阶实作　还原对象并顺序修改数组

```sh
go run ./cmd/learn -deep 282
go test -overlay=./_deep282/overlay.json -v ./internal/settings -run '^TestDeep282'
```

在 `_deep282/path.go` 重建 [`ApplyPathOp`](../go/internal/settings/path.go)，用[进阶测试](../go/internal/settings/deep282_test.go)检查。

## 连续操作要读到上一步的结果

打开 [共用操作序列](../tests/fixtures/settings.json)，手推 `paths` 和 `removed`。

1. 借用托盘的默认数组，先改第一只盒子的名字，再追加一只杯子。
2. 增加一个没有继承来源的标签，把颜色改成红色。
3. 依次移走第一件商品、取消新标签、取消颜色。预期只剩杯子，标签回到原集合，颜色恢复蓝色。
4. 另试空路径的 `unset`。这次恢复的是整个在线配置的继承层，最终根节点仍然要是对象。

原版 DSH 的 [`mutate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L368-L376) 用前一次的结果驱动下一次。[`member`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L194-L198) 沿路径找继承来源，数组的直接删除会提前走另一条分支。最后看 [`Reflect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L101-L109) 附近怎样删对象键。[TypeScript 实现](../ts/settings-path.ts) 和 Go 版都有这个先后关系。若把每次操作都套在最初的对象上，最后改颜色时托盘就会意外回到原样。

[281 为什么数组末尾有时可以写](281-slotindex.md) ← [全书目录](README.md) → [283 改了主题色为什么地址还在](283-coldfields.md)
