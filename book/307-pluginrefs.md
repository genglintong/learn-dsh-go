# 307 同一个插件有两个名字该保留哪一个

上次扫描出三条合法链接，可店员只关心两个插件。第一个叫 `@shop/stock`，后两个都指向 `fruit`，展示名却不同。更麻烦的是，上一轮自动补进模型上下文的资料里也可能带着同样的链接。

先写下你期望显示的顺序，再决定去重应该放到哪一步。编辑器给文字加高亮时，三处都要标记。宿主查询插件时，查同一个包两次会浪费一次读取。让负责查资料的那一层做去重，两种需求就能同时满足。

在 `go` 目录运行

```sh
go run ./cmd/learn 307
go test -v ./_work -run '^Test307'
```

在 `_work/307_pluginrefs.go` 补全 `FirstMentions`。先读[用例](../go/learn/307_pluginrefs_test.go)，再对照[参考实现](../go/learn/307_pluginrefs.go)。

## 用四行输入推一下

| 顺序 | 谁写的 | 包 | 标签 | 要做什么 |
| --- | --- | --- | --- | --- |
| 1 | 系统 | box | 引导 | 跳过 |
| 2 | 用户 | box | 苹果 | 记住 |
| 3 | 用户 | stock | 库存 | 记住 |
| 4 | 用户 | box | 别名 | 跳过 |

先故意把第一行登记进 `seen` 再判断来源。第二行立刻被挡住，原本属于用户的“苹果”消失了。把来源检查移到登记前，再用包名作键。切片负责输出顺序，字典只负责判断是否见过，免去遍历 Go 字典时不确定的顺序。

## 进阶实作　限制引用的来源与去重范围

```sh
go run ./cmd/learn -deep 307
go test -overlay=./_deep307/overlay.json -v ./internal/plugin -run '^TestDeep307'
```

在 `_deep307/reference.go` 重建 [`UniqueReferences`](../go/internal/plugin/reference.go)，用[进阶测试](../go/internal/plugin/deep307_test.go)检查。

现在消息是分块的。读出 `source.kind` 后，还要遍历 `content`，只取类型为 `text` 的块。进阶样例把第三个包藏进工具结果，再让用户改一个已有包的展示名。结果只能有 `fruit` 和 `stock`，首次出现的“树”保留。

## 原版 DSH 把判断放在哪里

[`parsePluginMentions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/grammar.ts#L97-L103) 用上一章的终点接着扫描，仍然按出现次数返回。[`uniqueReferences`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L167-L174) 把谁说的和哪一种块都检查完，才进入链接扫描。最后 [`seen`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L174-L181) 只记包名。[课程 TS](../ts/plugin-reference.ts)把这三步放在不同的函数里，可以单独观察语法层的三条和输入层的两条。

留一道反向检查。把所有消息来源都改成 `plugin-reference`。正确结果为空。否则自动回填的文字又能触发新一轮回填。

[306 为什么一个表情会把插件链接切错](306-pluginmention.md) ← [全书目录](README.md) → [308 提到十一包时模型究竟能看到多少](308-pluginrecall.md)
