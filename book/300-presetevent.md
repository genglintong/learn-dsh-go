# 300 从会话头读出的预设为什么过期了

到这里父代理可以在内存里找到正确版本。进程重启时指针和引用数都没有了。如果只读会话头，会丢掉用户在开口之前做过的切换。我们需要一段可以重复计算的恢复逻辑。

在 `go` 目录运行

```sh
go run ./cmd/learn 300
go test -v ./_work -run '^Test300'
```

在 `_work/300_presetevent.go` 补全 `FoldPreset`。先读[用例](../go/learn/300_presetevent_test.go)，再对照[参考实现](../go/learn/300_presetevent.go)。

## 跟着三列走一遍

把同一份记录从头读到尾。表里第二列是输入，第三列是你处理完这一行后唯一需要带走的值。

| 位置 | 输入 | 当前预设 |
| --- | --- | --- |
| 会话头 | store | store |
| 第一条 | 普通备注，提到 gift | store |
| 第二条 | 选择 gift | gift |
| 第三条 | 选择 fruit | fruit |

在 Go 里保留一个 `current`，每次进入循环先看事件种类。小实验只写 `selected`，进阶版用完整名字 `agent-preset/selected`。给最后一条普通事件也塞一个编号，确认它不会覆盖上面的结果。

这种从有序记录计算当前状态的函数就叫**投影**。同一组输入运行多少次都得到相同结果。不要在函数里读当前目录，也不要在这里执行插件工厂，否则重放本身会重复产生动作。

## 进阶实作　把会话头和选择事件折成一个值

```sh
go run ./cmd/learn -deep 300
go test -overlay=./_deep300/overlay.json -v ./internal/preset -run '^TestDeep300'
```

在 `_deep300/definition.go` 重建 [`Project`](../go/internal/preset/definition.go)，用[进阶测试](../go/internal/preset/deep300_test.go)检查。

## 空值也是需要表达的状态

原版 DSH 用 [`agentPresetSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/session.ts#L34-L39) 同时表达编号和空值。[`init`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/session.ts#L37-L41) 从会话头开始，老会话可能没有这个字段。[`apply`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/session.ts#L41-L46) 只处理指定类型的事件，其他输入原样返回。

[TypeScript 的 projection](../ts/preset.ts)保留 `null`。Go 用空串表示尚未选择，`Project` 接受已经解开的事件。纯函数面对非字符串输入会保留旧值。真正读磁盘时还要做更严格的校验，最后一章会让损坏事件明确失败。

动手时先跑头部没有后续事件的输入，再跑两次切换的输入。这个顺序能排除把起始值写死成当前默认的错误。

[299 同名换版后子代理继承哪一套](299-presetchild.md) ← [全书目录](README.md) → [301 只在第一句话之前允许切换](301-presetswitch.md)
