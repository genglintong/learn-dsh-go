# 95 文字说成功，结构化结果能入账吗

上一章的价格是给人看的。现在一个结算程序要把两个商品的总价相加，不能让它从一行自然语言中猜出数字。让服务同时返回 `text` 和 `structuredContent`，再故意让二者不一致。

## 第一步　把看似相同的七写成两份 JSON

```json
[
  {"content":[{"type":"text","text":"amount=7"}],"structuredContent":{"total":7}},
  {"content":[{"type":"text","text":"amount=7"}],"structuredContent":{"total":"7"}}
]
```

工具的 `outputSchema` 声明 `total` 必须是整数。第一份合格。第二份虽然人能读懂，程序收到的却是字符串。在 Go 用 `encoding/json` 解到 `map[string]any`，第一份通常得到 `float64`，还要再验证没有小数部分。

在 `go` 目录运行

```sh
go run ./cmd/learn 95
go test -v ./_work -run '^Test95'
```

在 `_work/95_mcpschema.go` 补全 `CheckReceipt`。先读[用例](../go/learn/95_mcpschema_test.go)，再对照[参考实现](../go/learn/95_mcpschema.go)。

## 第二步　把失败分到正确的一层

| 服务的表现 | 结果 | 调用者接下来能做什么 |
| --- | --- | --- |
| JSON-RPC 返回错误 | `MCP_REQUEST_FAILED` | 核对方法、参数和服务状态 |
| `isError=true`，数量为零 | `MCP_TOOL_ERROR` | 根据业务规则调整数量 |
| 服务称成功，输出类型不匹配 | `MCP_INVALID_RESULT` | 检查契约版本和服务输出 |
| 没声明输出约束，只返回文字 | 成功 | 作为文字消费，避免推断金额类型 |

先把校验写到所有分支之前。试试“业务拒绝”，原本清楚的数量错误会被缺少结构化字段掩盖。把请求错误和业务拒绝放在前面，再检查成功结果的结构。此处验证的是形状，`total=700` 也可能符合整数约束，核价还得另做。

## 第三步　原版 DSH 何时编译校验器

从 [`compileOutputCheck`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L350-L372) 看工具目录同步时如何准备校验器。运行时先在 [`mcpRequestError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/diagnostic.ts#L110-L129) 分辨请求故障，再看 [`isError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L242-L255) 如何决定是否校验成功输出。[`createExecutor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L477-L504) 把业务拒绝和可读文本送回工具运行时。

[Go 投影器](../go/internal/mcp/render.go)使用 JSON Schema 库，[TS 投影器](../ts/mcp-results.ts)使用 Ajv。两端不为远端声明自动下载其他文档。小练习只验证整数，正式运行时按每个工具的输出声明验证。各校验器遇到多重错误、格式和扩展关键字时可能给出不同的诊断。

## 进阶实作　校验成功结果并保留原始错误分类

```sh
go run ./cmd/learn -deep 95
go test -overlay=./_deep95/overlay.json -v ./internal/mcp -run '^TestDeep95'
```

在 `_deep95/render.go` 重建 [`project`](../go/internal/mcp/render.go)，用[进阶测试](../go/internal/mcp/deep95_test.go)检查。

先让函数只抽取文本返回。然后依次修复业务失败、缺失 `structuredContent`、结构不符。回到仓库根目录运行 `node --test --test-name-pattern='SDK mcp Go validates successful' tests/contract.mjs`。服务刻意让数量 8 的回执给字符串、9 的回执缺少结构。即使都附有金额文字，也不能通过。

[94 读到二进制资源后，模型会看到什么](94-blobview.md) ← [全书目录](README.md) → [96 网络断在半行，哪次读取才算完成](96-mcpstream.md)
