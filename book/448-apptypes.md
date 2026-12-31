# 448 接口文档怎样带上恰好够用的类型

店铺公开了 `read(): Promise<Order>`。如果只把这一行给模型，它看不懂 Order。若把宿主的每个类型都塞进回答，又会挤占本来用来解决问题的上下文。

今天做一个可停下来的查字典过程。订单引用明细，明细又引用所属订单。先问自己，沿着这两个名字查下去，凭什么能结束？

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 448
go test -v ./_work -run '^Test448'
```

打开 `_work/448_apptypes.go`，补全 `TypeShelf`。先读[测试输入和预期](../go/learn/448_apptypes_test.go)，再核对[参考实现](../go/learn/448_apptypes.go)。

## 先按图走，再按目录排

纸上写出四张卡片，依次为 Line、Currency、Money、Order。Order 指向 Line。Line 指向 Order 和 Money。其余两张没有后继。

1. 建一个 `map`，把名字映射到后继数组。基础题已经替你从声明文本中提取好了这些名字。
2. 队列起点只有 Order。取出它，先记已见，再放入 Line。此时队列长度仍为 1。
3. 取出 Line，放入 Order 和 Money。第二次取到 Order 时已经有标记，跳过。取完 Money，队列空了。
4. 遍历最初的目录按顺序输出，结果是 Line、Money、Order。这与访问顺序不同。无关类型 Currency 没有出现在任何一条可达路径上。

每个名字最多展开一次。即使相同名字被放入多次，后续读取只做一次 map 检查。

## 用反例检查实现

试试从 `MoneyExtra` 开始。用 `strings.Contains` 搜索签名会误带 Money。进阶版先按单词拆开签名，再精确查询。

另一个隐蔽错误是最后直接遍历 map。Go 没有承诺遍历顺序，连续两次返回的文字可能不同。对照实验和后续请求都需要稳定顺序，所以最后一遍回到原目录。

## 原版 DSH 怎样处理这一步

- [`queryServiceApi`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/api-catalog.ts#L13117-L13144)　比较服务目录与精确查询。后者从哪些方法签名提取类型？描述文本会不会成为入口？
- [`referencedTypeClosure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/api-catalog.ts#L13090-L13105)　留意原版何时标记、何时展开声明和停止。画一条回到起点的边，证明循环会停。
- [`queryEventApi`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/api-catalog.ts#L13151-L13177)　同一收集器也能从单个事件签名出发。核对精确查询所需的类型与整个目录有何区别。

原版按轮扫描类型目录，匹配后将声明作为下一批搜索输入。Go 维护名字到索引的表并推进队列，TS 用映射和集合完成相同步骤。课程里的提取规则只服务当前目录的标识符，它没有实现完整的 TypeScript 类型检查器。

## 进阶实作　接口文档怎样带上恰好够用的类型

```sh
go run ./cmd/learn -deep 448
go test -overlay=./_deep448/overlay.json -v ./internal/appspec -run '^TestDeep448'
```

编辑 `_deep448/inspect.go` 中的 `dependencies`。检查[进阶断言](../go/internal/appspec/deep448_test.go)，再对照 [Go 运行时](../go/internal/appspec/inspect.go)和 [TypeScript 的 `closure`](../ts/app-tools.ts)。

真实服务 `agents` 和事件 `agent/status` 在固定版分别带回 81 个和 5 个引用类型。用上一章的 `inspects effective` 场景核对，再用进阶题的四张卡片检查具体入选的是谁。大目录的数量能提示变化，小目录的精确成员才能说明变化发生在哪里。

[447 为什么在配置目录看到了停用的插件](447-appschema.md) ← [全书目录](README.md) → [449 查不到接口时模型能据此修正什么](449-appinspect.md)
