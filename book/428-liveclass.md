# 428 能不能并行，先问谁还有资格回答

有两张标签等待打印。调度器准备先问工具“你能和其他调用并行吗”。就在这时目录被换掉。即使最终执行入口会拒绝旧工具，调用旧工具提供的判断函数还安全吗？

分类器也是插件提供的代码。这里给它加一个计数器。目标是旧定义的分类次数为零。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 428
go test -v ./_work -run '^Test428'
```

打开 `_work/428_liveclass.go`，补全 `ClassifyOffer`。先读[测试输入和预期](../go/learn/428_liveclass_test.go)，再核对[参考实现](../go/learn/428_liveclass.go)。

## 调度决定和工具结果分别记录

`parallel` 表示允许与其他调用同时进行。`exclusive` 表示单独调度。它们都没有承诺工具一定能执行。

| 当前定义 | 分类器表现 | 分类次数 | 调度结果 |
| --- | --- | --- | --- |
| 已经失效 | 会返回真 | 0 | exclusive |
| 有效 | 明确返回真 | 1 | parallel |
| 有效 | 返回假 | 1 | exclusive |
| 有效 | 抛出异常 | 1 | exclusive |

1. 以 `exclusive` 初始化具名返回值。分类只是可选的性能优化。拿不到结论时仍然要交给准备流程处理，不能漏掉这一项。
2. 用 Go 的短路运算先判断 `current`。只有在定义有效、且存在分类器时才调用 `safe`。两次调用都有可能来自外部实现。
3. 用 `defer` 在这一小段分类逻辑内处理 `panic`。将结果恢复到独占模式。继续运行后面的准备阶段，让它对错误做出正式处理。
4. 对照[第 12 章的调度实验](12-batch.md)，把“等待单独执行”和“提前报错”画成两个不同的状态。

## 用反例检查实现

把两个调用的顺序写成 `safe() && current()`。已经失效时同样会得到 `exclusive`，第一条测试却会报告错误。原因在于 `safe` 已经多执行了一次。再把分类器改成抛错，检查后续用例能否继续运行。

## 原版 DSH 怎样处理这一步

- [`executionMode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L162-L178)　只在查到定义并且它给出了并行判断时才尝试分类。找出所有退回独占的路径。
- [`toolStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L506-L513)　对照本步已声明的定义和根注册表当前的对象。注意命中名字之后的第二个条件。
- [`concurrencySafe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L169-L178)　分类器返回假值、调用抛出异常和没有分类器这三种情况最终如何进入调度？

原版 `executionMode` 在调用分类器前重新解析定义，只接受严格的 `true`。Go 的 `parallel` 用 `current()` 和 `ConcurrencySafe` 串起两道判断，TS 在 `parallel` 内先调用 `current`，再读取 `concurrencySafe`。原版还能处理根目录组合异常与多层作用域。课程的动态检查在这里针对已接入的 MCP 工具。

## 进阶实作　能不能并行，先问谁还有资格回答

```sh
go run ./cmd/learn -deep 428
go test -overlay=./_deep428/overlay.json -v ./harness -run '^TestDeep428'
```

编辑 `_deep428/tools.go` 中的 `parallel`。检查[进阶断言](../go/harness/deep428_test.go)，再对照 [Go 运行时](../go/harness/tools.go)和 [TypeScript 的 `parallel`](../ts/tools.ts)。

运行 `TestDeep428ClassifyOnlyLiveDefinitions`。第一次允许并行，第二次令同一个工具失效，第三次换成未注册名字。总分类次数仍应为一次。这里用了有分类器的测试工具。店铺的实际打印工具默认独占，不能从这项单元测试推断打印机必然会并行。

[427 断开连接和工具下架，哪次会忘记选择](427-loadmemory.md) ← [全书目录](README.md) → [429 点过一次允许，为什么还是没有打印](429-secondlook.md)
