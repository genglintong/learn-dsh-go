# 90 两个请求同时发出，哪一个先返回

前面用的搜索和后台作业都由宿主自己实现。现在假设另一支团队已经写好了铅笔报价服务，它能查价格，也能给出商品目录。怎样让 Agent 使用它，同时保留自己的审批、轮次和故障恢复？

MCP 是模型上下文协议。把它想成双方约定好的请求和响应格式。宿主主动连接服务，模型只会看到宿主发布的工具。我们先用一对管道跑通，把网络放到第 96 章。

## 第一步　先看三种编号

在仓库根目录打开[服务配置](../examples/mcp.patch.yml)，用两条固定请求试试[示例服务](../examples/mcp-server.mjs)。机器上需要 Node，纯 Go 练习可以直接跳到下一步。

```sh
node examples/mcp-server.mjs <<'END'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
END
```

你会收到两行回复，第二行有 `lookup` 和 `label.price`。中间那行没有 `id`，它是单向通知。这是一次手动走旧版握手的演示。自动连接还会先探测新协议，详见第 96 章。

| 哪里来的编号 | 例子 | 管到哪里 |
| --- | --- | --- |
| 模型提出的工具调用 | `cost` | 从助手消息到工具结果 |
| 宿主发给价格服务的请求 | `41` | 一条连接的待回复集合 |
| 会话事件序号 | `17` | 落盘顺序和恢复引用 |

恢复时可以从事件序号找到旧调用。旧连接上的 `41` 不会因此变成一个还在工作的远端请求。

## 第二步　故意让尺子先回来

在 `go` 目录运行

```sh
go run ./cmd/learn 90
go test -v ./_work -run '^Test90'
```

在 `_work/90_rpcpair.go` 补全 `MatchReplies`。先读[用例](../go/learn/90_rpcpair_test.go)，再对照[参考实现](../go/learn/90_rpcpair.go)。

请求顺序是 `41 → pencil` 和 `42 → ruler`。先给每个编号分一个位置，再遍历回复。收到 `42` 时先填位置 1，并删除等待项。收到第二份 `42` 时查找已经失败，保留第一份。若下一条是早已结束的 `40`，位置 0 必须仍是空的。

把实现暂时改成按到达顺序追加。观察阅读器的“倒序送达”，再看测试为什么同时检查顺序和条数。生产实现用等待通道代替结果切片，每个调用可以独立返回。

## 第三步　原版 DSH 在哪里交出协议处理

[`createTransport`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/transport.ts#L33-L49) 从受信配置读命令、参数和目录。[`connectGeneration`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/connection.ts#L383-L395) 为这次连接创建客户端，[`connect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/generation.ts#L35-L58) 交给客户端做协议协商。[`run`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/generation.ts#L74-L88) 追踪未结束的操作，并把连接退出传给它们。编号分发在其依赖的 MCP SDK 内部。原版这里的 `pending` 保存操作，和练习中按编号索引的表用途不同。

看[Go 读取循环](../go/internal/mcp/stdio.go)怎样在一个协程里读取整行，在锁内取出并删除对应的等待通道，离开锁后再发送。[TS 连接](../ts/mcp-wire.ts)用 `Map` 保存每一对完成和拒绝回调。两端都从宿主配置启动子进程，模型传入的 `quantity` 只进入 JSON 参数。

## 进阶实作　让一条回复只能结算一个请求

```sh
go run ./cmd/learn -deep 90
go test -overlay=./_deep90/overlay.json -v ./internal/mcp -run '^TestDeep90'
```

在 `_deep90/wire.go` 重建 [`unpack`](../go/internal/mcp/wire.go)，用[进阶测试](../go/internal/mcp/deep90_test.go)检查。

先只返回 `f.Result`，观察编号错配和同时出现 `result`、`error` 时的失败。加回信封校验后，在 `go` 目录运行 `go test -race -run '^TestReverseWireAndCancel$' ./internal/mcp`。这次测试启动的子进程只在收到第二条请求后才倒序回复，第三条请求没人回答。最后检查等待表归零。

边界也值得实测。测试宿主给子进程的父环境放了一组临时回环配置。原版和课程版都剔除了模型凭据。原版允许传递模型服务地址，课程的标准流传输只继承选定的常规环境变量，默认也隔离这个地址。

[89 三次变化，应该通知一次还是两次](89-burst.md) ← [全书目录](README.md) → [91 第二页没来，第一页能交付吗](91-mcpcursor.md)
