# 153 让程序知道 read 需要什么参数

## 只剩一个工具名，模型靠什么写对参数

上一章公开工具列表只有 `run_code`。如果模型现在写 `tools.read("price.txt")`，它知道文件名，却没有交给工具一个参数对象。你可以直接告诉它要写 `tools.read({file_path:"price.txt"})`。但当可用工具随步骤变化，手写的例子很容易落后于实际能力。

在 `go` 目录运行

```sh
go run ./cmd/learn 153
go test -v ./_work -run '^Test153'
```

在 `_work/153_ptctype.go` 补全 `BindingType`。先读[用例](../go/learn/153_ptctype_test.go)，再对照[参考实现](../go/learn/153_ptctype.go)。

## 用 Go 写出程序要读的声明

从熟悉的结构体想起。`FilePath string` 是这次读取必须有的字段，`Offset *int` 用指针区分没给和给了零。把两行改成程序看到的类型声明。

```ts
type ReadArgs = {
  file_path: string
  offset?: number
}
```

第一步，把字段名保留下来。第二步，把整数写成 TypeScript 的 `number`，把省略许可写成字段后的问号。第三步，把这份结构放在 `ToolArgsMap` 的 `read` 成员里。程序对 `tools.read` 使用 `await`，等到的是 `ToolOutputMap` 的同名成员。把 `offset` 后的问号删掉，再看看只给文件名的正确示例哪里显得矛盾。

这里的类型帮助模型读懂约定。程序运行前会擦掉类型，宿主仍要检查真实参数。测试里的 `tools.read({})` 可以通过语法检查，派发给工具后会得到 `INVALID_ARGS`。不要用类型提示代替执行时的检查。

## 原版 DSH 怎么处理十几层嵌套

从 [`renderToolsSdk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ts-types.ts#L309-L320) 开始，先看排序和读图的特例，再读 [`ToolArgsMap`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ts-types.ts#L321-L331) 看同一个键如何约束输入和输出。接着逆向走到 [`jsonSchemaToTs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ts-types.ts#L241-L248)。不支持的结构可以回退到 `unknown`，支持的结构交给 [`renderSupportedSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ts-types.ts#L113-L125)，显式记录父子节点，逐个完成子文档。

## 进阶实作　把工具参数翻译成类型

```sh
go run ./cmd/learn -deep 153
go test -overlay=./_deep153/overlay.json -v ./internal/ptc -run '^TestDeep153'
```

在 `_deep153/config.go` 重建 [`shape`](../go/internal/ptc/config.go)，用[进阶测试](../go/internal/ptc/deep153_test.go)检查。

在 [TS 的 typeOf](../ts/ptc-config.ts) 和 Go 的 `shape` 中找出对象、数组和枚举三个分支。课程用深度限制和 `JsonValue` 兜底，覆盖常用结构。试把属性名改成 `file-path`，它必须加引号才能进入声明。最后回看 `SDK` 里生成的参数表，确认左侧名称恰好与上一步会派发的名称对应。

[152 模型只看到一个工具，读文件的能力去了哪里](152-ptcroot.md) ← [全书目录](README.md) → [154 第二段程序该带上哪些变量](154-ptccopy.md)
