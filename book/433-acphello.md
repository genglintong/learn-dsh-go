# 433 编辑器连上以后先问什么

前一章已经能把工具找不到的原因告诉模型。现在换个操作者。店主从编辑器打开仓库，想把一张价签拖入对话框。编辑器在第一次请求模型之前，需要知道该不该显示上传入口。

ACP 是编辑器和 Agent 之间的通信协议。我们先只启动一个读标准输入、写标准输出的进程。客户端先发 `initialize`，服务端回答支持的版本和能力。此时**还没有会话**，也不该出现模型推理费用。

```json
{"jsonrpc":"2.0","id":7,"method":"initialize","params":{"protocolVersion":99,"clientCapabilities":{}}}
```

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 433
go test -v ./_work -run '^Test433'
```

打开 `_work/433_acphello.go`，补全 `EditorHello`。先读[测试输入和预期](../go/learn/433_acphello_test.go)，再核对[参考实现](../go/learn/433_acphello.go)。

## 第一步　把能力分配给正确的对象

1. 在纸上画两列。连接列写协议版本、能否内联图片。会话列写工作目录和历史。此刻第二列留空，因为同一编辑器稍后可以连续打开两个目录。
2. 在 `EditorHello` 建立初值 `EditorReply{Version: 1}`。服务端只有这一个实现版本。若直接回显 99，客户端会按一个服务端没实现的版本继续交谈。
3. 把存储是否支持至少一种 ACP 图片格式折叠为 `store`。再看模型输入集合，只有精确命中 `image` 才抬起能力位。目录查询失败用 `nil` 表示。保留已经算出的版本。
4. 分别输入 `[text]`、`[text image]`，再把附件服务关掉。记录三次对话框应不应该出现上传入口。预期依次为关、开、关。

### 在测试里只换一个条件

在 [Test433EditorHello](../go/learn/433_acphello_test.go) 的循环里，`c.inputs` 是模型能接收的内容类型，`c.store` 表示宿主能否保管合适的图片。先固定客户端版本为 99，手算以下三次调用。练习通过后，把这段放到自己练习目录的 `Test433EditorHello` 函数末尾，重跑本章的 `go test -v` 命令。

```go
withImage := []string{"image", "text"}
both := EditorHello(99, true, withImage)
noStore := EditorHello(99, false, withImage)
noCatalog := EditorHello(99, true, nil)
t.Log(both, noStore, noCatalog)
```

| 只改变什么 | 返回的 `Version` | 返回的 `Image` | 为什么 |
| --- | --- | --- | --- |
| 两个条件都满足 | 1 | `true` | 宿主能保存，模型也声明接收图片 |
| 撤去存储 | 1 | `false` | 知道模型支持图片，仍无法保证附件能留下来 |
| 保留存储，模型目录查询失败 | 1 | `false` | 暂时只能承诺文本 |

把后两次的返回值并排放在调试器里。仅看编辑器收到的响应，能判断故障出在哪一边吗？回到原版的 `supportsAcpImagePrompts` 分别找两个短路点。这正是排查上传入口消失时要查两处状态的原因。

## 用反例检查实现

先把函数改成只看模型。第三组测试里模型可收图，附件服务却没法保存。编辑器如果放行上传，下一步会拿到一条不能持久化的消息。把判断前移到握手后，再模拟目录查不到的情形。降级到纯文本可以继续工作。

`requested` 在这个小函数里故意没有参与计算。把 `99` 换成 `1` 观察结果，再思考将来支持多个版本时应在哪层新增协商逻辑。负数和错误类型由外层 RPC 解析检查。

## 原版 DSH 怎样处理这一步

- [`initialize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L179-L193)　沿返回对象查看版本的来源，数一数会话能力的三个键。把客户端版本改大时哪个字段仍然恒定？
- [`supportsAcpImagePrompts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/content.ts#L89-L103)　附件服务缺失、媒体类型不相交和目录查询失败都能走文本。逐个找出短路发生在哪里。
- [`admitAcpPrompt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/content.ts#L123-L161)　沿提示词入口找到使用握手结果的地方。能力位影响下一次输入的接纳，声明了仍要复查具体路由。

Go 的 `serveACP` 在启动时从当前模型目录取输入能力，`Config.Capabilities` 负责生成响应。TS 的 `dispatch` 在连接中保留 `images`。原版在每次初始化时异步查询模型信息，还检查允许的媒体类型交集。基础练习把这一组检查折成两个输入。练习中的 `true` 不能证明某个真实提供商一定接收图片。

## 进阶实作　编辑器连上以后先问什么

```sh
go run ./cmd/learn -deep 433
go test -overlay=./_deep433/overlay.json -v ./internal/acp -run '^TestDeep433'
```

编辑 `_deep433/session.go` 中的 `Capabilities`。检查[进阶断言](../go/internal/acp/deep433_test.go)，再对照 [Go 运行时](../go/internal/acp/session.go)和 [TypeScript 的 `dispatch`](../ts/acp.ts)。

进阶测试把上面的请求交给真正的 `Serve`，只提供配置，没有注入创建会话的工厂。若握手试图创建会话，测试马上暴露依赖方向错误。再检查 `sessionCapabilities` 中的 `resume` 和 `close`，以及刻意缺席的 `load`。下一章才给这个连接选择目录。

[432 怎样把拒绝原因交还给正确的那次调用](432-errorticket.md) ← [全书目录](README.md) → [434 同一间店换了路径还能恢复吗](434-acpdir.md)
