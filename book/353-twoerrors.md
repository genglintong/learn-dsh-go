# 353 请求没写全和查不到插件有什么区别

让模型停用库存。第一次只说目标是 `include:stock`，少了开关。第二次把开关补成 `false`，却把名字写成了一个不存在的条目。结果都没有改变库存，但修复动作完全不同。前一次需要补参数，后一次应该重新读清单。

在 `go` 目录运行

```sh
go run ./cmd/learn 353
go test -v ./_work -run '^Test353'
```

在 `_work/353_twoerrors.go` 补全 `ManagementReply`。先读[用例](../go/learn/353_twoerrors_test.go)，再对照[参考实现](../go/learn/353_twoerrors.go)。

## 写下到底收到了什么

在 Go 里声明 `var enabled bool`，它一开始就是 `false`。拿它当输入容器，你没法区分没有传开关和明确要求关闭。基础练习用 `*bool` 示范这种区别。指针为 `nil` 时没有提供，只有判定非空之后才读取指向的布尔值。

| 输入情形 | 到达管理器 | 报给模型的层次 |
| --- | --- | --- |
| 没给 enabled | 否 | 工具参数错误 |
| 已给 false，行不存在 | 是 | 管理回执带失败原因 |
| 已给 false，且可以修改 | 是 | 管理回执说明应用情况 |

基础题把空名字和未给目标合并。运行时保留原版对字段存在性的判断。Go 从 `args` 取值时把第二个返回值保留下来，`on, hasFlag := args["enabled"].(bool)`。TS 在 [run](../ts/sdk-plugin-tool.ts) 里检查类型，写成 `if (!enabled)` 会误伤关闭操作。

## 进阶实作　为少参数和业务拒绝建立不同的出口

```sh
go run ./cmd/learn -deep 353
go test -overlay=./_deep353/overlay.json -v ./cmd/dsh -run '^TestDeep353'
```

在 `_deep353/sdk_plugin_tool.go` 重建 [`runTool`](../go/cmd/dsh/sdk_plugin_tool.go)，用[进阶测试](../go/cmd/dsh/deep353_test.go)检查。

## 沿两条结果路径回到模型

先在纸上画出工具调用和管理操作两个方框。缺少开关会停在外框里，目标不存在则要走进内框，取到一个有失败原因的结果再返回。

原版 DSH 在 [`ToolArgsError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L141-L146) 抛出缺参错误。到了管理器内部，[`unknown-plugin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L975-L981) 表示查询已执行，但清单里没有这个标识。回到工具层的 [`withNextStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L141-L147)，它把失败整理成一份能读的管理结果。

打开[共用断言](../tests/sdk-plugin-tool.mjs)，找 `separates argument failures`。先读第一组的 `error.code`，再读后面的 `message.content[0].text` 并解析 JSON。第二组即使 `isError` 为假也要检查 `application`。进阶测试故意给出未知行和明确的关闭，只有读出 `failed`、`changed=false` 和重新列出清单的建议才能通过。课程还会清空未确认的目标，避免把任意输入继续传回。

[352 同一份清单为何要返回两种形状](352-toolview.md) ← [全书目录](README.md) → [354 写入成功后模型该怎样向用户解释](354-nextaction.md)
