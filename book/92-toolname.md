# 92 两个不同的工具为什么撞名

现在价格服务同时提供 `label.price` 和 `label_price`。把工具名直接交给模型，点号可能不符合提供方的命名要求。只把点号换成下划线，又会让两个入口挤在同一个名字上。

## 第一步　只改一个字符

在 `go` 目录运行

```sh
go run ./cmd/learn 92
go test -v ./_work -run '^Test92'
```

在 `_work/92_toolname.go` 补全 `ExposedName`。先读[用例](../go/learn/92_toolname_test.go)，再对照[参考实现](../go/learn/92_toolname.go)。

先实现最短的一版。拼上 `mcp__shop__`，再把不合规的字符换成下划线。打开阅读器的“带点的原名”和“下划线”，在纸上写出两条结果。它们都得到 `mcp__shop__label_price`。如果注册表后写覆盖先写，看似正常的请求会走错远端方法。

| 原名 | 公开名 | 发回服务时的 name |
| --- | --- | --- |
| `lookup` | `mcp__shop__lookup` | `lookup` |
| `label_price` | `mcp__shop__label_price` | `label_price` |
| `label.price` | `mcp__shop__label_price_c0a67b5e8457` | `label.price` |

## 第二步　把 64 个位置分清楚

名称完整合规且不超过 64 个字符时保留原样。否则先算出由服务名、一个零字节和原名组成的输入，用标准库 SHA-256 生成标识，取前六个字节写成十二个十六进制字符。还需要一个下划线，留给可读前缀的上限就是 `64 − 12 − 1 = 51`。

把摘要输入换成清洗后的名字，试试 `label.price` 与 `label/price`。你会发现相同的清洗结果又产生了相同的后缀。把原始名字留在内存中，注册时检查冲突。这个短标识只用来区分工具，权限仍由当前作用域判断。

## 第三步　原版 DSH 如何送回原名

读 [`publicToolName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L155-L162)，对照合规短名的提前返回与后缀计算。[`syncTools`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L193-L222) 先在临时表里检查重复，[`createMcpToolDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L431-L446) 把公开名与输入结构交给注册表。再回到 [`callTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L234-L248)，发送时使用闭包里的原名。

在[Go 注册处](../go/internal/mcp/host.go)找到 `remoteTool.raw` 和 `public`。在 [TS 注册处](../ts/mcp.ts)找 `Entry`。试着从公开名反推原名，长度超过 51 时马上就会遇到信息丢失。让定义对象保留两种名字，避免了这个问题。

## 进阶实作　还原原版命名空间和截断规则

```sh
go run ./cmd/learn -deep 92
go test -overlay=./_deep92/overlay.json -v ./internal/mcp -run '^TestDeep92'
```

在 `_deep92/host.go` 重建 [`PublicName`](../go/internal/mcp/host.go)，用[进阶测试](../go/internal/mcp/deep92_test.go)检查。

先让进阶代码只返回拼接结果，再复做阅读器的长名输入。两个工具可以有完全相同的前 90 个字符。测试要求它们都不超过 64，且最终名称不同。小练习先处理 ASCII，正式 Go 实现按 UTF-16 码元逐位替换，和原版 JavaScript 对非基本平面字符的处理保持一致。

[91 第二页没来，第一页能交付吗](91-mcpcursor.md) ← [全书目录](README.md) → [93 加载成功了，为什么这一批还不能用](93-mcpload.md)
