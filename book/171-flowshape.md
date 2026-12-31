# 171 要求交回单价，却没定义单价是什么

## 先检查自己画的表单

开始询价之前，你给同事一张表，上面只有 `price` 和 `qty` 两栏，底部写着“务必填写 cost”。同事再认真也不知道该往哪写。这个问题发生在表单设计时，应由派发任务的一方处理。

在 `go` 目录运行

```sh
go run ./cmd/learn 171
go test -v ./_work -run '^Test171'
```

在 `_work/171_flowshape.go` 补全 `RequiredKeys`。先读[用例](../go/learn/171_flowshape_test.go)，再对照[参考实现](../go/learn/171_flowshape.go)。

## 把约束写成一份普通数据

```json
{
  "type": "object",
  "properties": {"price": {"type": "integer"}},
  "required": ["price"],
  "additionalProperties": false
}
```

1. 从最外层开始。模型最终要调用名为 `structured_output` 的工具，参数必须是一份对象。价格可以是整数，根却不能直接写成 `integer`。
2. 看声明表 `properties`。它解释出现某个键时怎样检查这个值。只有出现在 `required` 中的键才必须提供。把 `required` 中的单词改成 `cost`，在发给模型前就该失败。
3. 试着增加 `minimum`。通用 JSON Schema 有这个能力，固定版本的工作流只支持其中一部分。悄悄忽略约束会让调用者以为所有返回值都经过了检查。
4. 给 `note` 只写 `description`，不写类型。这表示一个允许任意普通 JSON 数据的子节点。整张表的根仍然必须是对象。

## 原版 DSH 怎样拒绝一份坏规则

[`assertObjectJsonSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L397-L406) 明确根类型，[`checkSchemaNode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L227-L244) 用栈走过每个子节点。看 [`checkObjectSchemaTail`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L203-L222) 如何回到外层做交叉检查。工作流把这一类问题转成 [`UNSUPPORTED_SCHEMA`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L262-L275)。这里连模型输入都还没生成，应该修调用方。

## 进阶实作　核对可用的结构化规则

```sh
go run ./cmd/learn -deep 171
go test -overlay=./_deep171/overlay.json -v ./internal/workflow -run '^TestDeep171'
```

在 `_deep171/structured.go` 重建 [`Supported`](../go/internal/workflow/structured.go)，用[进阶测试](../go/internal/workflow/deep171_test.go)检查。

[Go 的 Supported](../go/internal/workflow/structured.go)和 [TS 的 supported](../ts/workflow-structured.ts) 都把是否支持规则本身，和接下来核对实际值分成两个函数。课程端限制递归深度为 128，原版使用显式任务栈。不要据此承诺任意深度都能互通。

[170 第二件商品先到了，谁能继续下一步](170-flowlane.md) ← [全书目录](README.md) → [172 单价明明是数字，为何命中两次也算错](172-flowunion.md)
