# 430 标签已经打印，换表后应由谁交回回执

打印机已开始处理第 1 张标签，店铺此时换了目录。新目录改变了回执格式。这次结果要用哪一版格式？如果收尾时又检查了一次目录，是否应该把成功改成失败、再发一次？

上一章的时点在工具开始前。这一章把变更移动到工具运行期间。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 430
go test -v ./_work -run '^Test430'
```

打开 `_work/430_inflight.go`，补全 `FinishLabel`。先读[测试输入和预期](../go/learn/430_inflight_test.go)，再核对[参考实现](../go/learn/430_inflight.go)。

## 确认外部操作已经开始

在草稿里画两条线。上面是旧请求的准备、打印、接收结果，下面是店铺发布新表、接收下一次调用。打印服务先分配序号，随后才把回执交给 Agent。

1. 创建旧定义 A，`Print` 递增计数器，`Render` 把序号渲染成“旧格式”。创建新定义 B，输出“新格式”。
2. 准备时验证 `selected`、`current()`、打印和渲染函数。如果现在已经是 B，旧请求一次也不能发送。
3. 在 `selected.Print()` 内把活动目录改成 B。也就是说，这次变化发生在打印开始之后，旧调用已占用了第 1 个序号。
4. 收到成功结果时，用本次执行保存的输出规则解释序号。检查得到“旧格式 #1”。下一次调用重新选择 B，得到“新格式 #2”。
5. 额外让服务报告普通失败，检查发送次数只增加一。这里统计打印服务收到了多少条请求，普通失败不能证明一张实体标签是否已经打印。

```sh
go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$/^调用发出后$'
```

## 用反例检查实现

在 `Print` 返回后改用 `current().Render`，会得到“新格式 #1”。若检测到换表就重发一次，计数会变成二。两种错误都可能给用户一条看似合理的成功消息，只有检查格式和底层次数才会暴露。

## 原版 DSH 怎样处理这一步

- [`dispatchedDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L135-L145)　核对原版已捕获的定义从哪里读取。为什么在途结果与执行前的再次查找使用不同函数？
- [`bodyInvoked`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L341-L353)　执行前最后检查一次，随后标记已调用。等待工具返回期间同一名字可能已经重新注册。
- [`createSuccessResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L624-L635)　结果跟随执行所用的定义校验和渲染。切换目录不会把旧结果送给另一份工具的渲染函数。

原版 `dispatchToolBody` 进入工具体后，用本次执行的工具解释返回值。结果校验和渲染见 `createSuccessResult`。课程练习用两个可见格式帮助区分。真实 MCP 测试使用相同的工具声明，靠两个序号验证调用次序。Go 和 TS 的 `send` 保存本次的远端条目。连接明确拒绝旧会话时，另有[第 97 章的受限重试](97-reconnect.md)，不能根据普通换表自行发起。

## 进阶实作　标签已经打印，换表后应由谁交回回执

```sh
go run ./cmd/learn -deep 430
go test -overlay=./_deep430/overlay.json -v ./internal/mcp -run '^TestDeep430'
```

编辑 `_deep430/host.go` 中的 `send`。检查[进阶断言](../go/internal/mcp/deep430_test.go)，再对照 [Go 运行时](../go/internal/mcp/host.go)和 [TypeScript 的 `send`](../ts/mcp.ts)。

关注 `TestDeep430FinishAlreadySent`。模拟打印机只在真正接收第一条请求后才切换活动代。它同步调用 `publish`，因此如果有人拿着目录读锁等待整个工具体结束，更新就拿不到写锁。让读锁只保护身份检查。真实三端实验中，第一条请求的回执暂存到第二条到达，按各自 ID 完成结算。

[429 点过一次允许，为什么还是没有打印](429-secondlook.md) ← [全书目录](README.md) → [431 直接点名 read，为什么连审批都没有](431-rootpath.md)
