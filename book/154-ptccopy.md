# 154 第二段程序该带上哪些变量

## 为什么同一个数字会打印两种值

模型现在可以写出能运行的程序。它想分两轮下单，第一轮先记住价格，第二轮重新报价。如果每次都从空环境开始，第二轮就找不到第一次留下的函数。另一个极端是把所有程序直接拼接起来，相同的 `const` 声明会冲突，已经执行过的 IO 还会再跑一遍。

设想在同一个持久环境里，依次提交下面两段代码。每次只交一行，第二行开头重新声明了价格。

```ts
const price = 6; const quote = () => price
const price = 8; inspect(price, quote())
```

把函数想成保存了它出生时作用域的读取器。第二次直接读取价格会得到 8，调用旧函数却还读到 6。下面先解决新程序的入口，下一章再处理结束时的交接。

在 `go` 目录运行

```sh
go run ./cmd/learn 154
go test -v ./_work -run '^Test154'
```

在 `_work/154_ptccopy.go` 补全 `ScopeInputs`。先读[用例](../go/learn/154_ptccopy_test.go)，再对照[参考实现](../go/learn/154_ptccopy.go)。

## 标明每个名字由哪段程序创建

1. 在旧列表中写下 `price` 和 `qty`。扫描新声明，只包含 `price`。用集合做查询，沿旧列表原顺序输出，结果只剩 `qty`。
2. 如果把 `price` 也带入，让它和当前的词法声明进同一个块，会出现重声明冲突。若先删除旧作用域，又会破坏旧闭包。让旧函数继续引用它当时的作用域。
3. 把价钱换成有 `value` 字段的对象，再修改字段。复制的仍是同一个对象的引用，两个程序都能看到新值。共享测试里的 `row.qty++` 正是用来揭示这层区别。

## 原版 DSH 怎么找到变量

[`scanProgram`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/evaluators/scoped-repl.ts#L55-L70) 解析语法树，允许顶层等待。注意 [`bindingNames`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/evaluators/scoped-repl.ts#L304-L318) 对 `const {price: unit} = row` 取的是 `unit`。再看 [`buildProgramSource`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/evaluators/scoped-repl.ts#L140-L154) 怎样整理带入的变量、当前声明和读取器。原版对 `var` 还有单独处理，小练习只讨论词法声明。

## 进阶实作　在编译前区分新旧声明

```sh
go run ./cmd/learn -deep 154
go test -overlay=./_deep154/overlay.json -v ./internal/ptc -run '^TestDeep154'
```

在 `_deep154/compile.go` 重建 [`compile`](../go/internal/ptc/compile.go)，用[进阶测试](../go/internal/ptc/deep154_test.go)检查。

Go 先用 esbuild 去掉类型，再用 JavaScript 语法树取得绑定。[TS 的编译器入口](../ts/ptc-compile.ts)直接读 TypeScript 节点。比较两边如何处理顶层 `return`、模块导入和重复声明。这里运行的是受限的程序片段，课程没有为它开放 Node 的模块系统。

[153 让程序知道 read 需要什么参数](153-ptctype.md) ← [全书目录](README.md) → [155 程序抛错后还能用上一次的值吗](155-ptcretain.md)
