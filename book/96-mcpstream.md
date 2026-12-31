# 96 网络断在半行，哪次读取才算完成

前几章的服务通过标准输入输出，每行承载一条 JSON。换成远端 HTTP 后，一次响应可以是普通 JSON，也可以是一串服务器发送事件，简称 SSE。网络交给我们的第一块字节，可能只有两个字母 `da`。

## 第一步　把分块和事件分开

在 `go` 目录运行

```sh
go run ./cmd/learn 96
go test -v ./_work -run '^Test96'
```

在 `_work/96_mcpstream.go` 补全 `ReadEvent`。先读[用例](../go/learn/96_mcpstream_test.go)，再对照[参考实现](../go/learn/96_mcpstream.go)。

同一条回复被分成两个网络块。第一块的最后两个字母是 `da`。第二块从 `ta: ` 开始。合起来，按行读取后得到下面的内容，末尾还有一行空行。

```text
: heartbeat

data: {"id":3,
data: "result":{"text":"price=7"}}

```

先把每次读取到的字节单独解码，第一块就会失败。再只按行读取并立刻解码，第一条数据行缺少右括号。最后按三个阶段做，先恢复行，再拼接同一事件的所有 `data` 行，遇到空行后才交给 JSON 解码器。

在阅读器里选择“缺少空行”。即使末尾碰巧是右括号，这个事件仍未提交。选择“另一个编号”，即使事件完整，它仍不能唤醒请求 3。回看第 90 章，分帧和编号归属是两个相邻判断。

## 第二步　从真实请求里认出协议版本

在仓库根目录执行

```sh
npm run build
node --test --test-name-pattern='SDK mcp Go performs Streamable HTTP' tests/contract.mjs
```

| 临时服务给出的响应 | 宿主后续请求 | 观察什么 |
| --- | --- | --- |
| 不支持 `server/discover` | `initialize`、`notifications/initialized`、`tools/list` | 后续请求沿用协商的版本和会话 |
| 声明支持 `2026-07-28` | 直接 `tools/list` | 每次请求携带协议版本、方法和相应的名称 |
| 支持新版却缺少完整结果类型 | 首次目录校验失败 | 模型拿不到半成品工具目录 |

第二种服务明确返回 `resultType=complete`。目录和资源还要提供缓存期限和作用域。把[示例服务](../examples/mcp-server.mjs)临时副本里的结果类型去掉，完整 DSH 的新版协商会拒绝不合规的结果。四个常规组合覆盖两种协商路径与两种响应格式。

## 第三步　对照原版 DSH 的传输边界

[`createTransport`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/transport.ts#L33-L49) 选择通道，[`StreamableHTTPClientTransport`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/transport.ts#L42-L48) 接受固定的服务地址和请求头，握手由 [`connect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/generation.ts#L47-L61) 转交 SDK。[`run`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/generation.ts#L74-L88) 负责中止连接上的未完成工作。原版插件没有自行拼接每个 SSE 事件。

[Go HTTP 通道](../go/internal/mcp/http.go)和 [TS 通道](../ts/mcp-wire.ts)在宿主内实现分帧。两端默认禁止自动跟随重定向，HTTP 错误正文不会进入模型提示。只在已协商会话的请求被拒绝时检查少量诊断来判断能否重连。本课的 HTTP 验收全部在本机回环服务上完成。

## 进阶实作　在不完整的字节流上恢复事件边界

```sh
go run ./cmd/learn -deep 96
go test -overlay=./_deep96/overlay.json -v ./internal/mcp -run '^TestDeep96'
```

在 `_deep96/http.go` 重建 [`events`](../go/internal/mcp/http.go)，用[进阶测试](../go/internal/mcp/deep96_test.go)检查。

进阶用例把整条数据流拆成逐字符读取，先后插进通知和编号 2 的结果。最终要求得到编号 3 的价格 7，目录更新信号还要留给刷新循环。加上未结束的最后一条事件，确认调用方收到失败，避免用半个响应结算。

[95 文字说成功，结构化结果能入账吗](95-mcpschema.md) ← [全书目录](README.md) → [97 服务过期了，这次调用能再发吗](97-reconnect.md)
