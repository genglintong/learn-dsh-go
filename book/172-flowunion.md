# 172 单价明明是数字，为何命中两次也算错

## 一张能填写的表也会收到不合格的值

回到本单元开头。单价必须为整数时，字符串 `"7"` 和数字 `7` 在屏幕上相似，解码到 Go 却是不同类型。更隐蔽的故障来自两条都有道理的规则。试让价格恰好匹配整数和普通数字中的一条。

在 `go` 目录运行

```sh
go run ./cmd/learn 172
go test -v ./_work -run '^Test172'
```

在 `_work/172_flowunion.go` 补全 `SingleBranch`。先读[用例](../go/learn/172_flowunion_test.go)，再对照[参考实现](../go/learn/172_flowunion.go)。

## 先用真值表预测

| 输入 | integer | number | oneOf |
| --- | --- | --- | --- |
| `"7"` | 否 | 否 | 拒绝 |
| `7` | 是 | 是 | 拒绝 |
| `7.5` | 否 | 是 | 接受 |

遍历每个分支，命中一次就给 `hits` 加一。写到这里先故意改成“第一次成功就返回 true”，重新运行测试。第二行会立刻暴露错误。再改回检查总数是否刚好等于一。真实业务如果只需要整数，直接声明 `integer` 就够了，这张表专门用来练习有重叠的约束。

回到实际子会话。它发出一次不合格的 `structured_output`，应该收到带字段位置的失败。接下来的更正属于原来的子会话，不能再生一个同事消耗第二份总额。若它最终只返回外观看似 JSON 的聊天文本，工作流中这个位置仍然是 `null`。

## 原版 DSH 什么时候允许重试

先读 [`checkValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L487-L510) 给分支累计成功次数的过程，再读 [`oneOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L511-L529) 如何在所有候选退出后决定接受与否。[`validateJsonSchemaValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/structured.ts#L93-L105) 位于专用工具内部，抛出的参数错误会变成可供模型修正的结果。注意与上一章的区别，这次有一个真正收到过模型请求的子会话。

## 进阶实作　核对每一层的实际返回值

```sh
go run ./cmd/learn -deep 172
go test -overlay=./_deep172/overlay.json -v ./internal/workflow -run '^TestDeep172'
```

在 `_deep172/structured.go` 重建 [`Check`](../go/internal/workflow/structured.go)，用[进阶测试](../go/internal/workflow/deep172_test.go)检查。

在 [Go 的 Check](../go/internal/workflow/structured.go) 和 [TS 的 check](../ts/workflow-structured.ts) 中顺着 `order.price` 找到错误位置。再跑一次 `go test -count=1 -v ./cmd/dsh -run '^TestWorkflowOrder$'`。本单元的整数案例中共发出五次请求，父会话两次，数量一次，单价两次。若改成三次父请求，就要查是否把一份子报告重复送给了父会话。

[171 要求交回单价，却没定义单价是什么](171-flowshape.md) ← [全书目录](README.md) → [173 换一个模型询价，会影响下一位同事吗](173-flowroute.md)
