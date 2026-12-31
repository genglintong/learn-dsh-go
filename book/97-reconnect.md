# 97 服务过期了，这次调用能再发吗

网络断了，铅笔订单究竟有没有提交？如果远端已经处理了订单，只是回复丢失，再发送一次就可能多买一份。为了看清行为，本课仍使用没有外部副作用的报价服务，给它加两个计数器。

## 第一步　分别数收到几次和执行几次

在仓库根目录运行

```sh
npm run build
node --test --test-name-pattern='SDK mcp Go reconnect policy' tests/contract.mjs
```

打开[对照测试](../tests/sdk-mcp.mjs)中的 `attempts` 和 `executed`。第一个计数器在服务收到请求时增加，第二个在拒绝检查之后增加。临时服务把第一次请求拦在检查处。下表记录一次完整调用结束时的观察。

| 第一次的结果 | 重新建连 | 请求次数 | 进入业务处理的次数 |
| --- | --- | --- | --- |
| 有会话的工具收到 404 | 是 | 2 | 1 |
| 400 且指出会话未初始化 | 是 | 2 | 1 |
| 资源读取遇到同一种会话失效 | 是 | 1 | 0 |
| 普通 503 | 否 | 1 | 0 |

最后一行的零来自服务端的计数器。客户端单凭 503 并不知道业务有没有执行。所以恢复连接与补发请求必须分别决定。

在 `go` 目录运行

```sh
go run ./cmd/learn 97
go test -v ./_work -run '^Test97'
```

在 `_work/97_reconnect.go` 补全 `RetryDecision`。先读[用例](../go/learn/97_reconnect_test.go)，再对照[参考实现](../go/learn/97_reconnect.go)。

## 第二步　画出连接更换的时序

1. 连接 A 上的查询被明确拒绝。旧目录还保留着 `lookup`，旧执行函数绑定的却是已经失效的连接。
2. 等待连接 B 完成协商和目录同步。等待期间调用者可以取消，也可能超过本次等待预算。
3. 用原名在 B 的目录里查找。如果 B 缺少这个工具，立即停止。不能擅自等 C 出现。
4. 找到新的执行函数，补发一次。即使 B 再次拒绝，也不循环重试。

在阅读器切换“已补发过”和“等待时撤销”。这两条都保留了明确拒绝这个前提，结果仍是停止。把五个判断当作五个位，独立练习枚举 32 种组合，只有一种允许补发。

## 第三步　原版 DSH 把判断放在哪里

[`sessionRejected`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/diagnostic.ts#L165-L171) 只在对应的 HTTP 错误分类里检查状态和诊断。[`replacement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/connection.ts#L306-L327) 生成一次等待，下一次连接尝试成功或失败都会解决它。[`refusal`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/connection.ts#L328-L331) 给确定被拒的调用附上这次等待。[`sendAgain`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L314-L333) 在新的目录里按原名取出执行者，调用前再次检查取消。

[Go 连接管理](../go/internal/mcp/host.go)把替代目录写在旧连接上，再关闭通知通道。等待方收到关闭信号后才读取结果。[TS 连接管理](../ts/mcp.ts)给每个连接关联一个只解决一次的 Promise。两端的常规断线恢复可以有多次尝试，单个调用的补发机会仍然只有一次。

## 进阶实作　把重发限制在紧邻的一代连接内

```sh
go run ./cmd/learn -deep 97
go test -overlay=./_deep97/overlay.json -v ./internal/mcp -run '^TestDeep97'
```

在 `_deep97/host.go` 重建 [`retryTarget`](../go/internal/mcp/host.go)，用[进阶测试](../go/internal/mcp/deep97_test.go)检查。

先用一个已经关闭的通知通道和一个仍然存在的新工具走通。再把原名从新目录移除，最后让取消与通知都已就绪。Go 的 `select` 可以任选一个就绪分支，所以取到目录以后还要检查 `ctx.Err()`。本课验证指定服务拒绝的可观察结果，不为任意远端业务提供恰好一次执行保证。

[96 网络断在半行，哪次读取才算完成](96-mcpstream.md) ← [全书目录](README.md) → [98 有两个网页服务，谁接这次请求](98-webroute.md)
