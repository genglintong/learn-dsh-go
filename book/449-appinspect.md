# 449 查不到接口时模型能据此修正什么

模型想弄清 `present` 接受哪些参数。它把方法拼成 `list`，宿主却只返回“执行失败”。模型可能反复换实例名，始终碰不到真正的问题。

这一章让错误告诉调用者**应该改什么**。先实现一条从查询入口到实例选择的短路径，再接回完整的宿主注册表。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 449
go test -v ./_work -run '^Test449'
```

打开 `_work/449_appinspect.go`，补全 `InspectDesk`。先读[测试输入和预期](../go/learn/449_appinspect_test.go)，再核对[参考实现](../go/learn/449_appinspect.go)。

## 一层只回答一个问题

从正确的调用开始，提供方 `Config`，方法 `listConfigs`，输入里的目标是 `include:present`。一次只改一项，记下哪个函数最先拒绝它。

| 改动 | 被拒绝的层 | 可以采取的动作 |
| --- | --- | --- |
| Config 改成 Settings | 提供方 | 重新列出目录 |
| listConfigs 改成 list | 方法 | 打开该提供方的方法清单 |
| 编号改成数字 | 输入声明 | 改成字符串 |
| 编号改成空串 | 参数语义 | 提供一个有内容的编号 |
| 编号改成 missing | 目标查找 | 按包名重新列出实例 |

Go 基础题让 `value` 的类型为 `any`，用带布尔返回值的类型断言区分字符串和数字。把输入格式检查和找不到目标分开，可以避免向不存在的实例发起真正操作。

## 用反例检查实现

把参数检查提到最前，故意同时给出不存在的提供方和数字编号。现在得到“类型错误”。但此时甚至还没有选中方法，也就没有依据知道输入应该是什么类型。

另一种错误是把提供方抛出的所有异常换成同一个错误码。第 447 章已经能准确报告目标不存在，这里要保留它。

## 原版 DSH 怎样处理这一步

- [`registration`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/inspect-registry.ts#L168-L178)　观察 query 查注册表、选择方法、调用提供方前三段的顺序。未知提供方会不会执行用户输入？
- [`validateInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/inspect-registry.ts#L339-L350)　读 validateJsonSchemaValue 的参数，观察为什么额外字段会在进入具体服务前就被拒绝。
- [`INSPECT_TARGET_NOT_FOUND`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/inspect-config.ts#L115-L123)　查找已声明但当前没有的条目，比较通用执行异常和带目标错误码的 InspectError。

原版从注册表取出方法的输入 Schema，先验证，再把参数交给提供方。Go 从同一份公开目录加载规则，复用现有的 `workflow.Check`。TS 用 `check` 校验。普通的宿主执行错误包装成 `INSPECT_FAILED`，已带业务分类的错误则保留原码。模型看到的说明和 SDK 事件里的错误分类分别测试。

## 进阶实作　查不到接口时模型能据此修正什么

```sh
go run ./cmd/learn -deep 449
go test -overlay=./_deep449/overlay.json -v ./internal/appspec -run '^TestDeep449'
```

编辑 `_deep449/inspect.go` 中的 `Inspect`。检查[进阶断言](../go/internal/appspec/deep449_test.go)，再对照 [Go 运行时](../go/internal/appspec/inspect.go)和 [TypeScript 的 `inspect`](../ts/app-tools.ts)。

进阶测试最后补了一条正确的 `Runtime.getVersion`。无论前面失败多少次，注册表都得继续可用。回仓库根运行 `node --test --test-name-pattern='^DSH sdk .*distinguishes method' tests/contract.mjs`，分别比对消息文本、错误类型和错误码。把提供方名字拼错时，先列目录通常比重复这条请求更有用。

[448 接口文档怎样带上恰好够用的类型](448-apptypes.md) ← [全书目录](README.md) → [450 两张收据只有一张存在时应该交付几张](450-apppresent.md)
