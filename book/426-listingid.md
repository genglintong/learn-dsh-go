# 426 同名标签工具为什么不能接手旧请求

上一章拒绝了一次本来就没有声明的写入。现在给店铺接一台打印机。模型拿到 `label`，参数是空对象。它思考时，另一个会话让店铺重新发布目录。新旧两份目录里都有 `label`，名字、说明、参数甚至底层连接全部相同。旧请求还能让打印机动起来吗？

先跑[换表实验](../docs/labs/live-tools.md)中的“模型回复前”。第一次请求应该返回 `UNKNOWN_TOOL`。接着发起新请求，拿到的第一张标签编号仍是 1。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 426
go test -v ./_work -run '^Test426'
```

打开 `_work/426_listingid.go`，补全 `PinListing`。先读[测试输入和预期](../go/learn/426_listingid_test.go)，再核对[参考实现](../go/learn/426_listingid.go)。

## 先把两个时刻画在纸上

MCP 是 Agent 向外部服务查询能力、发起工具调用的一套协议。这里一家店就是一个 MCP 服务。目录 A 和目录 B 是同一家店两次**完整发布**的结果。

| 时刻 | 模型手上的名字 | 当前目录 | 旧请求的检查 |
| --- | --- | --- | --- |
| 发出模型请求 | lookup、label | A | 从 A 捕获 label |
| 收到目录变动通知 | lookup、label | A | 通知还没有提供新的完整目录 |
| 新目录读取并交付 | lookup、label | B | A 与 B 已经不同 |
| 模型要求打印 | label | B | 不能执行 |
| 再问一次模型 | label | B | 新请求可以执行 |

1. 把 `source` 看成一个随时可能换掉内容的盒子。`source.Active` 指向当前目录。记录变量 `captured`，让它保留本次请求看到的那一份。
2. 第一次查找就检查工具名。如果当时没有 `label`，返回一个始终为假的函数。后来再上架也不会改变旧请求。
3. 如果查到了，返回一个函数，调用它时再读 `source.Active`。这就是闭包，它同时记住了最初的目录和以后能找到当前目录的位置。
4. 用 `first := PinListing(source, "label")` 捕获一次。先不动目录，调用 `first()` 得到真。再分配一份同样内容的 `ShopListing`，把它交给 `source.Active`，此时 `first()` 应该为假。

## 用反例检查实现

把指针比较换成判断当前目录是否仍有同名项。只测“断开连接”时看不出错误。用最后一条断言，两份完全相同的名字列表会让错误实现放行。另一个常见错误是在每次收到通知时马上清空旧列表。回到[第 91 章](91-mcpcursor.md)，想想第二页还没读完时谁能保证下一份目录可用。

## 原版 DSH 怎样处理这一步

- [`capture`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/step.ts#L22-L32)　看原版怎样一次收集当前根目录和调用者作用域内的可用定义。留意快照的颗粒度。
- [`createMcpToolDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L251-L268)　沿原始名字找到公开名称。每次成功同步都重新创建工具定义，连接仍可保持不变。
- [`declares`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/step.ts#L39-L46)　阅读原版按名称找到条目后使用的比较运算符。复用同一条连接能否保证旧定义仍在？

原版在 `ToolStep.capture` 保存具体工具定义，`declares` 对照条目本身。MCP 同步会重新构造定义。课程 Go 运行时在 `server.tool` 里让 `Current` 记住一次发布，TS 在 `tools` 里捕获 `gen`。这个近似依赖一个前提，当前实现每次完整同步都重新发布该店铺的全部远端工具。另一家店的定义不受影响，独立的加载器也不据此更换。

## 进阶实作　同名标签工具为什么不能接手旧请求

```sh
go run ./cmd/learn -deep 426
go test -overlay=./_deep426/overlay.json -v ./internal/mcp -run '^TestDeep426'
```

编辑 `_deep426/host.go` 中的 `tool`。检查[进阶断言](../go/internal/mcp/deep426_test.go)，再对照 [Go 运行时](../go/internal/mcp/host.go)和 [TypeScript 的 `tools`](../ts/mcp.ts)。

进阶断言让买家和访客共享连接，只有买家加载了标签工具。先判断作用域，再发布两份共用同一连接的目录。观察为什么只比较 `client` 会失败。真正在业务中必须保证旧目录不被就地修改。课程里读锁只覆盖当前代和选择记录的比较，打印机工作时已经释放。

[425 模型硬要写，谁保证文件没被改](425-missingwrite.md) ← [全书目录](README.md) → [427 断开连接和工具下架，哪次会忘记选择](427-loadmemory.md)
