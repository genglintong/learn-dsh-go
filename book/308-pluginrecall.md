# 308 提到十一包时模型究竟能看到多少

店员一次点了十一种插件，其中一个安装包声明了十五行插件。假如把完整配置和说明文件原样拼进请求，最短的一句提问也能变得很长，还可能带出本机目录。现在要从已有信息里挑出足够判断“装了没有、启用了没有”的那部分。

在 `go` 目录运行

```sh
go run ./cmd/learn 308
go test -v ./_work -run '^Test308'
```

在 `_work/308_pluginrecall.go` 补全 `RecallBudget`。先读[用例](../go/learn/308_pluginrecall_test.go)，再对照[参考实现](../go/learn/308_pluginrecall.go)。

## 先控制读取，再控制展示

先在纸上画两个方框。外框装的是要查询的包名，内框装的是某个包下的插件行。外框最多放八个包。十一减八，另有三个包未查询。进入某个包后，十五行最多展示十二行，依然报告 `rowCount = 15`。

把两个限制调换一下试试。先查全目录再把输出切短，虽然模型最后看到的行数一样，目录已经多做了三次无用的查询。把单包行数和包数量共用一个计数器，还会让第一个包耗尽所有名额。

## 进阶实作　只回填有界的插件摘要

```sh
go run ./cmd/learn -deep 308
go test -overlay=./_deep308/overlay.json -v ./internal/plugin -run '^TestDeep308'
```

在 `_deep308/reference.go` 重建 [`ExpandPluginReferences`](../go/internal/plugin/reference.go)，用[进阶测试](../go/internal/plugin/deep308_test.go)检查。

1. 用 `UniqueReferences` 得到有序引用。没有引用就原样返回。查目录前先检查取消信号，传给目录的名字只有选中的那一批。
2. 目录给出静态的行号与模块名，运行清单给出实例是否启用。用 `entryId` 连接，没找到实例时不编造一个停用状态。
3. 另加一条来源为 `plugin-reference` 的消息。目录不可用时保留明确的错误。请求已取消则直接返回取消错误，不能把取消误写成查无此包。

在 `go` 目录再运行 `go test ./internal/plugin -run 'TestPlugin(Recall|Limit|Safety)'`。查看[样例断言](../go/internal/plugin/plugin_test.go)，找出有运行实例的第一行和没有实例的第二行在字段上的差别。

## 原版 DSH 和课程的隐私差别

[`expandPluginReferenceMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L193-L205) 并行读取两份资料，[`MAX_ROWS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L151-L161) 限制每包行数，[`omitted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L208-L220) 把另有多少包补进摘要。原版 [`renderPluginReferenceContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L89-L104) 还提供配置目录和补丁路径，包所在目录等也可能进入请求。课程的 Go 和 [TS](../ts/plugin-reference.ts)只保留工作区内这一判断，不带这些绝对路径，也不把配置和说明正文带入。Go 顺序读取并在两次读取之间检查取消。前面的数量、来源、静态行与运行状态可以对照，完整提示文字有所区别。

[307 同一个插件有两个名字该保留哪一个](307-pluginrefs.md) ← [全书目录](README.md) → [309 包名里哪一个符号才分隔版本](309-pluginaddress.md)
