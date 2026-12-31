# 独立实战　总价对了就能验收吗

先判断这两份回答。你有三支笔和两本书，笔每支 7 分，书每本 20 分。单价只有查价服务知道。

| 记录 | 第一次模型请求之后 | 模型最后的回答 |
| --- | --- | --- |
| 甲 | 请求查书和笔，分别返回 20 和 7 | `total:61` |
| 乙 | 没有调用工具 | `total:61` |

如果只看最后一行，两个模型都答对了。现在要你写一个 **Go 报价程序**。它必须能解释每一分钱的来源，只接受甲。即使乙猜对了，宿主也没有取得这次的单价。这里用合成的整数价格练手，不接真实商店，不下单。

## 先独立做一次

建议完成[第 08 章](08-trace.md)、[第 12 章](12-batch.md)、[第 13 章](13-gate.md)和[第 17 章](17-repair.md)后尝试。从仓库根目录开始。已在 `go` 目录时跳过第一行。

```sh
cd go
go run ./cmd/learn cart
go test -v ./_cart -run '^TestCartInput$'
```

你会得到三份文件。`_cart/quote.go` 只给你类型、两个错误和 `Quote` 的空实现。`_cart/quote_test.go` 是可执行的需求。`_cart/gateway_test.go` 是最后一关，把同一份实现接到 HTTP 服务。你可以自行拆文件、加结构体和写测试。重复生成会保留已有文件。这里不依赖 `_work`，也不会把别章的答案补进来。

```go
func Quote(ctx context.Context, model harness.Model, lines []Line, fetch Price) (int, error)
```

`lines` 是用户确认的商品与数量。`model` 提出查价请求并给出候选总价。`fetch` 每次只收一个 SKU，也就是商品编号，返回单价和错误。这里的金额都用整数分。成功时返回总价与 `nil`，失败时返回 0 和错误。

**先合上提示**，画出三份数据分别由谁拥有。数量从哪里来？证据何时产生？一次查价返回后，模型和宿主各需要看到什么？想直接检查接口就读[六组测试](../go/learn/cart/quote_test.go)。

## 六组测试，每次只解决一件事

按顺序让测试一组一组通过。每次在 `go` 目录运行 `go test -v ./_cart -run '^TestCartInput$'`，替换最后的测试名即可。

| 测试名 | 行为要求 | 故意犯一个错，看它怎么失败 |
| --- | --- | --- |
| `TestCartInput` | 恰好两种不同的非空商品编号，数量各为 1–100。错误用 `ErrCart`。已取消时返回 `context.Canceled`。都不能调用模型或查价 | 把数量检查挪到模型返回以后，即使报错，次数也错了 |
| `TestCartWire` | 使用本仓库的 Go 运行时。两次模型请求，只提供 `unit_price`。保存原订单，按模型调用顺序回填两条单价 | 按订单顺序回填。书和笔的编号就会对不上 |
| `TestCartOverlap` | 两个只读请求可以同时进入 `fetch`。这个用例换了商品、单价、数量和调用 ID | 把查价包在同一把锁里，两个请求都到达才放行的测试就失败 |
| `TestCartTrust` | 每种商品只读一次。越权、重复查、夹带数量、未知工具、漏查、同批 ID 冲突或总价不符一律拒绝。有问题的请求不能进入 `fetch` | 只判断答案是否等于 61，连没有查价的乙也会过关 |
| `TestCartFailure` | 单价须在 1–1,000,000 分。读失败或越界时，按 ID 回填带错误标志的 `price_unavailable`，让模型完成第二轮，最终返回 `ErrUnverified` | 直接回填 `err.Error()`，内部细节就会流入模型 |
| `TestCartIsolation` | 12 笔订单同时进行，商品和调用 ID 相同，价格各自不同，任何一笔都不能读到别单的价格 | 把已查过的编号放进全局表。哪怕表有锁也会串单 |

订单 JSON 直接取 `json.Marshal(lines)` 的内容，放在第一条 `user` 消息。每次只公布一个函数工具。它的参数结构应当如下。

```json
{
  "type": "object",
  "properties": { "sku": { "type": "string" } },
  "required": ["sku"],
  "additionalProperties": false
}
```

价格服务只向工具体开放。允许模型请求 `{"sku":"book"}`，拒绝 `{"sku":"book","quantity":1}`。不要相信模型一定遵守声明。成功结果只回填十进制单价，最终回答须严格等于 `total:` 拼接宿主算出的总价。所有异常都要拒绝，运行时自身的错误可以原样返回。

**验收前加一个你自己的用例。** 例如第一次查价失败，第二次来了同 SKU 的另一个 ID，是否还会查第二次？这条能区分“开始前就预留”和“成功后才登记”。在文件中加 `TestMyCart`，先用错误版本证明它会失败，再修复。

```sh
go test -count=1 -v ./_cart
go test -race -count=10 ./_cart
```

竞态检查需要平台支持和可用的 C 编译器。它能发现共享内存访问冲突，不能替代“同一订单范围”“先后顺序正确”这些业务断言。第一条命令始终要独立通过。

## 卡住时，一次只看一个提示

### 只运行一个没有工具的模型，总价竟然通过了

把 `Quote` 想成宿主的收银员。它手里本来只有商品和数量。工具真的取到单价才会留下新的记录。模型最后写出的 61 没资格填这张记录。先要求有两条有效记录，再自行乘、加、比对。

### 回填的第一条为什么是书

```text
用户订单       pen × 3         book × 2
模型声明       b → book        p → pen
完成时序       p 可以先完成，也可以后完成
第二次请求     user → assistant(b,p) → tool(b,20) → tool(p,7)
宿主验算       3 × 7 + 2 × 20 = 61
```

选择 [NewSDKRegistry](../go/harness/tools.go) 的空 profile，避免混入默认工具。对照 [RunSDKObserved](../go/harness/app.go) 与[批次调度器](../go/harness/tool_batch.go)。设两次模型机会和两个并发槽位，让运行时负责调用关联与有序结算。订单里的 `sku` 与协议里的调用 ID 有不同用途。

### 用了互斥锁，为什么两次查询仍然卡住

想象 A 已经进了 `fetch`，要等 B 也进去才能继续。A 还握着锁，B 要先拿到锁才能查价。谁能帮它们解开？把检查及预留放在一次持锁期间，释放锁后再调用外部函数，最后持锁登记结果。互斥保护的是订单记录，价格服务有自己的执行时间。

### 两种价格都查到了，为什么还是要看事件

模型在同一批里还可能要求第三个不存在的工具。这条调用不会进入你写的查价函数。只在函数里登记成功的单价会漏过第三次尝试。核对运行时的 `tool.result` 数量、名称和错误，再核对你保存的真实单价。这是两种不同来源的证据。

## 带着六个问题对照原版 DSH

在本机阅读器中切换“正常报价”“直接猜中”“夹带请求”和“虚报总价”。先看第一处不同的事件，再打开两边的源码。网页运行参考解。验收自己写的版本请用 `go test ./_cart`。

| 检查点 | 原版入口 | 对照的责任 |
| --- | --- | --- |
| 工具清单 | [`toolStep.declarations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L143-L150) | 原版会查看当前作用域与这一步冻结的工具声明。Go 用空 profile 创建 SDK 注册表，只交给模型一个查价函数。 |
| 原始订单 | [`markAgentLoopRequest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L706-L724) | 原版冻结请求的消息和工具视图。这里由 Go 把订单序列化，另存一份不可交给模型修改的数量表。 |
| 并发声明 | [`isConcurrencySafe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L169-L179) | 原版只有明确得到 true 才允许并行。Go 允许两个不同 SKU 同时查价，预留与写回仍要加锁。 |
| 访问范围 | [`denialReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L281-L303) | 原版在执行前可以把权限拒绝变成工具结果。这里多一道订单内的业务检查，在进入查价函数前挡住越权和重复请求。 |
| 回填顺序 | [`createToolResultMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L252-L266) | 原版写入调用 ID、结果和错误信息，还能关联执行起点。Go 模型看到的两条结果必须按调用编号与声明配对。 |
| 最终验收 | [`toolCalls.length`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555-L570) | 原版在这条路径中遇到没有工具调用的完整回复就能结束。报价还要由 Go 根据实际单价和原始数量独立验算。 |

原版在这里提供的是工具、会话与调度机制。两种商品、价格范围和最终等式都是这道题由业务宿主制定的验收条件。只想读 TypeScript 时，也可以从[课程的 TS 工具注册表](../ts/tools.ts)和[运行时](../ts/runtime.ts)追一次工具结果。独立作业和参考解用 Go 编写。

## 接上 HTTP，再换一次模型

上面的六组测试使用函数充当模型。现在保留 `Quote`，只换 `model`。在 `go` 目录运行[网关测试](../go/learn/cart/gateway_test.go)。

```sh
go test -count=1 -v ./_cart -run '^TestGateway$'
```

它会在本机临时开一个 HTTP 服务，调用 [Go 的 Chat Completions 适配器](../go/harness/deepseek.go)。即使已经配置外部模型，这条命令也只用本机的固定回答。请按顺序在 `offlineChat`、`readAssistant` 和 `Quote` 的返回处停一下。

1. 第一笔请求有两条消息。`Quote` 只交出订单，测试在边界前补一条 `system`，要求一次查两种商品，再用约定格式作答。单价和总价都没有写进指令。
2. 响应先给下标 1 的笔，再给下标 0 的书。第 07 章的解析器按下标重组。原版 DSH 在 [`blocks.get`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L136-L150) 根据事件里的内容块下标找仍然开放的块，对已经关闭的块继续追加会报错。这里的下标只在一份响应内有效。
3. 第二笔请求共五条消息。系统指令、订单、助手提出的两项调用，以及按 `b → 20`、`p → 7` 排列的两条回复。价格服务拿商品编号，模型消息拿调用编号，组装流时用下标。这三种标识不能混用。
4. 宿主检查自己的单价与数量。把固定回答临时改成 `total:60` 再运行。即使两次请求都成功，验收仍会失败。改回 61。

**可选的真实网关。** 使用自己已获授权的服务，在环境中配置 `DSH_BASE_URL`、`DSH_MODEL` 和 `DEEPSEEK_API_KEY`。以下命令会发送合成订单、指令、工具声明与结果，可能计费。不要把凭据写进文件。`-count=1` 让 Go 每次都实际运行测试。

```sh
go test -count=1 -v ./_cart -run '^TestGateway$' -args -cart-live
```

本次通过 Magpie 调用 Kimi K3.1 Pro 时，日志显示“模型请求 2 · 工具请求 2 · 查价 2 · 配对 2”，最终验收 61 分。真实模型自己选 ID，可能改变调用顺序，也可能分两次询价。后者会超出本题的两轮限制。失败时先看次数，再排查网关兼容性。一次成功只证明本次合成订单经过了约定的检查。

## 做完再打开参考解

在 `go` 目录执行 `go test -race -count=1 ./learn/cart` 可以单独验证参考解，保留 `_cart` 里的作答。Go 按包编译。参考解把 `Quote` 写在 `quote.go`，把本次请求独享的 `ledger` 写在 `lookup.go`。如果只拿走前一个文件，就会遇到 `undefined: ledger`。你可以独立设计自己的数据结构，验收只检查对外行为。

从[订单入口](../go/learn/cart/quote.go)的返回值往回读，再看[查价工具](../go/learn/cart/lookup.go)里的锁。对照自己的版本，指出哪一行保证商品不越界、哪一行保证不会重复读取、哪一行阻止伪造总价。去掉其中一行，能否说出会变红的测试？

再想一个迁移问题。若要允许三种商品、每次仍只准两次查询同时执行，哪些数字是并发上限，哪些是订单长度，哪些是模型请求的轮数？能分别修改这三项并解释为什么，才算把这一套拆明白。

[回到全书目录](README.md) · [检验自己写的测试](prove.md) · [进阶 SDK 实验](../docs/labs/sdk-parity.md)
