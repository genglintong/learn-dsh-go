# 292 换了语言还找得到同一个预设吗

把“精简”翻译成另一种语言，昨天保存的会话还能找到原来的预设吗？如果把用户看到的字符串写入会话头，换语言、改文案和两个同名条目都会让查找变得不可靠。

在 `go` 目录运行

```sh
go run ./cmd/learn 292
go test -v ./_work -run '^Test292'
```

在 `_work/292_presetlabel.go` 补全 `PresetLabel`。先读[用例](../go/learn/292_presetlabel_test.go)，再对照[参考实现](../go/learn/292_presetlabel.go)。

## 一行里有三种文字

| 字段 | 货架例子 | 使用位置 |
| --- | --- | --- |
| 编号 | `store` | 配置引用、事件和恢复 |
| 标题 | 盘点货架 | 可选列表 |
| 说明 | 查找商品余量 | 详情 |

先给内置的 `minimal` 配一条翻译。把标题空着，应显示“精简”。然后给同一个编号手动填“盘点”。若先查翻译再看标题，第二次仍会看到“精简”，手动选择就丢了。

第三次把编号改成 `store` 并清空标题。没有翻译键时保留编号，读者仍能在故障报告中找到对应的配置。写测试时注意三次输入都从同一个词典开始，显示函数没有理由修改词典或预设本身。

## 进阶实作　只翻译未命名的内置预设

```sh
go run ./cmd/learn -deep 292
go test -overlay=./_deep292/overlay.json -v ./internal/preset -run '^TestDeep292'
```

在 `_deep292/definition.go` 重建 [`Display`](../go/internal/preset/definition.go)，用[进阶测试](../go/internal/preset/deep292_test.go)检查。

## 原版怎样判断内置项

原版 DSH 在 [`BUILT_IN_PRESET_KEYS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/display.ts#L17-L22) 为每个已知编号同时放标题键与说明键。[`isBuiltInPreset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/display.ts#L30-L32) 要求作者没有提供标题，[`presetDisplayText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/display.ts#L40-L49) 才取出成对的翻译。对于自定义项，它保留原有说明并在缺少标题时回退到编号。

Go 的 `Display` 接受一个翻译函数，测试可以把键变成带前缀的字符串，检查是否取对两个键。再读 [TypeScript 的 displayText](../ts/preset.ts)。原版区分未提供和明确传入空串，当前 Go 元数据把两者都解成空串。要复现这个边界，可以把标题改成 `*string`，分别处理 `nil` 与指向空串的指针。

最后在[示例补丁](../examples/presets.patch.yml)里找到“整理清单”。记住真正落到磁盘的名字是 `organizer`，下一章按顺序展示时仍会使用这个编号。

[291 关掉整组之后子项还能打开吗](291-presetstate.md) ← [全书目录](README.md) → [293 可选列表的第一项就是默认吗](293-presetorder.md)
