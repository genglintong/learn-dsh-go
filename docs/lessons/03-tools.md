# 工具的协议与执行

[本单元与原版 DSH 的逐步对照](../original-dsh.md#03-工具调用进入哪一道门)

上一单元的 `report 3` 已经走了两轮，但临时 dispatch 给两个调用都回复 `tool_placeholder`。这次让工具名确实选中本地函数：`catalog_status({})` 返回目录状态，`catalog_total({"quantity":3})` 返回按单价 7 计算出的 `total:21`。最后让未知工具、非法参数和非法调用批次各自进入正确的失败路径。

### 从占位结果到阶段通过

继续使用第 02 单元的练习工作树。在这里运行下面的命令，看断言当前停在哪里。

```sh
npm run lesson -- 02
```

用占位实现会得到 `tool_placeholder | tool_placeholder`。如果从干净的 `lesson-01` 单独开始，则先按 [第 02 单元](02-messages.md) 接上消息循环，旧实现只返回 `echo: report 3`。完成下文后重跑同一个 `npm run lesson -- 02`，再用 `npm run lesson -- 01` 回归单轮路径。原课程目录可以用 `git diff lesson-01 lesson-02 -- go/harness ts` 检查参考实现。当前版本的工具已进一步放进注册表，方法名变为 Go 的 `Registry.Dispatch` 和 TS 的 `Registry.dispatch`。 [Go tools.go](../../go/harness/tools.go) · [TS tools.ts](../../ts/tools.ts) · [Go runtime.go](../../go/harness/runtime.go) · [TS runtime.ts](../../ts/runtime.ts)

### 一个调用流经哪些边界

```json
{"id":"call-2","type":"function","function":{"name":"catalog_total","arguments":"{\"quantity\":3}"}}
```

运行时先验证同一助手消息中的调用身份，再将每个调用交给 dispatch。执行器用 `function.name` 查本地工具，解析参数并检查业务规则。运行时用原始 `id` 记请求、记结果，生成回填消息。以下是 `report 3` 的第二个工具完成时的事件，以及随后追加到消息数组的项。

```json
{"seq":6,"type":"tool.result","round":1,"tool":"catalog_total","callId":"call-2","text":"total:21"}
{"role":"tool","tool_call_id":"call-2","content":"total:21"}
```

`total bad` 中脚本构造的是形状合法的调用，参数对象为 `{"quantity":null}`。因此运行时允许进入 dispatch。工具返回 `invalid_arguments`，该值同时成为观察事件的 `code` 和模型收到的工具消息正文。最终应答由第二轮模型给出，CLI 仍退出 0。若同一批两个调用使用了同一个 ID，运行时直接返回 `invalid_model_response`，CLI 退出 1，且整个批次都不会执行。

### 替换两个语言的临时 dispatch

Go 在 `go/harness/tools.go` 保留调用信封类型，增加固定工具表。handler 接收已解析的对象，将返回值和校验结果分开。先编写状态工具，复用相同签名接入总价工具。下面是 `catalog_total` 可以直接使用的函数体，以及用表驱动的 dispatch。需要导入 `encoding/json`、`fmt` 和 `math`。

```go
type Tool struct {
    Name string
    Run  func(map[string]any) (string, bool)
}

func runTotal(args map[string]any) (string, bool) {
    quantity, ok := args["quantity"].(float64)
    if !ok || len(args) != 1 || quantity < 1 || quantity > 100 || math.Trunc(quantity) != quantity {
        return "", false
    }
    return fmt.Sprintf("total:%d", int(quantity)*7), true
}

func dispatch(call ToolCall) (string, Code) {
    for _, tool := range catalogTools() {
        if tool.Name != call.Function.Name {
            continue
        }
        var args map[string]any
        if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil || args == nil {
            return "invalid_arguments", "invalid_arguments"
        }
        if text, ok := tool.Run(args); ok {
            return text, ""
        }
        return "invalid_arguments", "invalid_arguments"
    }
    return "unknown_tool", "unknown_tool"
}
```

将 `{Name: "catalog_total", Run: runTotal}` 与第 021 课的状态工具放在 `catalogTools() []Tool` 返回的切片里。普通 `json.Unmarshal` 把 JSON 对象的数值解为 `float64`。利用这个事实先校验数值和整数性，再转 Go 的 `int`。对 `null` 还要检查 `args == nil`，因为反序列化可以成功。

TS 在 `ts/tools.ts` 定义 `Tool` 为 `{name: string; run: (args: Record<string, unknown>) => string | undefined}`。建 `const catalogTools: Tool[]`，填入 `{name: 'catalog_total', run: runTotal}` 和状态工具。这里 `undefined` 代表 handler 拒绝业务参数。dispatch 将它和解码错误统一映射为稳定代码。

```ts
function runTotal(args: Record<string, unknown>): string | undefined {
  const quantity = args.quantity;
  if (Object.keys(args).length !== 1 || typeof quantity !== 'number' ||
      !Number.isInteger(quantity) || quantity < 1 || quantity > 100) return undefined;
  return `total:${quantity * 7}`;
}

export function dispatch(call: ToolCall): { text: string; code?: string } {
  const tool = catalogTools.find(entry => entry.name === call.function.name);
  if (!tool) return { text: 'unknown_tool', code: 'unknown_tool' };
  const invalid = { text: 'invalid_arguments', code: 'invalid_arguments' };
  let args: unknown;
  try {
    args = JSON.parse(call.function.arguments);
  } catch {
    return invalid;
  }
  if (args === null || typeof args !== 'object' || Array.isArray(args)) return invalid;
  const text = tool.run(args as Record<string, unknown>);
  return text === undefined ? invalid : { text };
}
```

### 上游在相同边界上做了什么

上游 `NativeToolRegistry.get` 把工具名和作用域交给 `ToolEntries`，可以组合已注册的工具。课程在这一阶段只找两条固定定义。上游 `ToolExecutionPipeline.prepare` 还在执行前做快照、拒绝判定和前置策略处理，`capturedDefinition` 会在 dispatch 开始时重查定义是否仍匹配。课程在固定工具表里查找一次，进入 handler 前统一验证 JSON 对象，后面的单元再添加 profile 限制。 [NativeToolRegistry.get](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/native-registry.ts#L20-L33) · [ToolExecutionPipeline.prepare](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L252-L268) · [ToolExecutionPipeline.capturedDefinition](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L124-L143)

上游批次的 `parseArguments` 把空字符串视为 `{}`，畸形 JSON 保留为原文本供工具处理。课程最初的 CLI 对这两种输入都回填 `invalid_arguments`，按调用顺序执行并使用 `tool_call_id` 关联结果。上游 `runGroup` 允许并发安全的工具重叠执行，`BatchSettlement.commit` 仍沿模型顺序落盘并引用调用事件序号。课程第 12 阶段的 SDK 入口实现这段调度。 [executeToolBatch 与 parseArguments](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L54-L106) · [runGroup 的顺序提交](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L117-L149) · [BatchSettlement.commit](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L236-L269) · [第 12 阶段](../labs/sdk-parity.md#7-并发派发和有序结算) · [源码索引](../sources.md)

## 021 先拿一个无参数工具练手

状态工具只接受空对象 `{}`。用它先把工具表和消息回填接起来，把参数校验限制在“能解为对象、没有键”两项。即使某个客户端误加 `{"probe":true}`，也会收到一致的校验结果。

**动手**　在 Go 的工具表中将 `catalog_status` 绑定到 `return "catalog:ok", len(args) == 0`，TS 绑定到 `args => Object.keys(args).length === 0 ? 'catalog:ok' : undefined`。让脚本模型把用户输入 `status` 转为 `call-1` 和参数字符串 `{}`，然后运行两端 `run status`。

**验收**　第 3 个事件是 `tool.request`，有 `tool: "catalog_status"` 和 `callId: "call-1"`。第 4 个事件和最终正文都给出 `catalog:ok`，成功结果没有 `code` 字段。

**对照原版 DSH**　先看 [`defineContentToolFixture`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L498-L505) 如何登记一个有参数的 echo。去掉 text 后谁应拒绝空对象？本课的状态工具恰好相反，只允许空对象。 [Go 主线 03](../../book/03-call.md)

**排查**　若工具明明执行成功却没有结果事件，查 handler 返回值到事件追加点之间有没有提前退出。

## 022 区分名字和调用 ID

假设一次任务比较买两件和三件的价格，模型会发出两个同名调用。名称相同，因为执行器走同一个函数。两条结果仍需要不同的 ID，否则模型无法匹配结果与原来的数量。

**动手**　在两端练习脚本中暂时让 `report 3` 发同名的两个 `catalog_total`，`call-1` 传 3，`call-2` 传 2。完成 025 课后运行两端 CLI，检查两个请求和结果的 `callId`，再恢复一条状态加一条总价。

**验收**　临时调用的工具名相同，结果分别为 `call-1 → total:21`、`call-2 → total:14`。最终回答为 `total:21 | total:14`。两个不同的 ID 允许同名工具在同批出现。

**对照原版 DSH**　在 [`callId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L243-L250) 同时圈出 id 与 name。原版记录执行时还会给它分配一个事件序号，三个量各自回答不同问题。 [Go 主线 04](../../book/04-loop.md)

**排查**　同名工具的第二条结果覆盖第一条时，检查缓存键。用调用 ID 做关联，把工具名留给查找处理函数。

## 023 参数在 wire 上是字符串

外层 JSON 解开后，`function.arguments` 依然是一段文本。这样网络模型将来可以分段返回参数，adapter 先拼齐字符串，执行器再解成对象。直接把 arguments 定义为对象，会漏掉这层解码边界。

**动手**　在脚本模型给 `total 3` 构造调用。Go 用 `strings.Cut` 拆出动作和剩余参数，`strconv.Atoi` 成功后用 `json.Marshal(map[string]any{"quantity": quantity})` 序列化对象，再用 `string(params)` 填入 arguments。TS 用 `/^[+-]?\d+$/` 确认参数文本是十进制整数，再以 `Number` 转换并用 `JSON.stringify({ quantity })` 写成字符串。解析失败时设置 Go 的 `nil` 或 TS 的 `null`，都序列化为 `{"quantity":null}`。临时在 dispatch 入口打印这一字段，核对后移除。

**验收**　`total 3` 抵达执行器时 arguments 的类型为字符串，值为 `{"quantity":3}`。对它再解码一次才得到可以寻址 `quantity` 的对象。`total bad` 经同一入口得到 `{"quantity":null}`。

**对照原版 DSH**　[`toolInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L17-L38) 把内部参数字符串转换成 Messages 所需的对象。回到 Chat Completions，找出哪层负责给字符串加外层引号。 [Go 主线 06](../../book/06-http.md)

**排查**　观察解码前的值。若出现带反斜杠的外层引号，再查模型适配器是否对已有 JSON 字符串做了第二次编码。

## 024 解析后再判断对象形状

原始 JSON 读得出来，只能说明语法有效。`null` 为 Go 解出 nil map，在 TS 中 `typeof null` 又是 `object`，两端都需要明确拒绝。`[]` 在 TS 中也是对象，因此还要用 `Array.isArray` 排除。

**动手**　在练习脚本的状态调用里依次把 arguments 改为原始字符串 `null`、`[]`、`{` 和 `{}`，每次构建后执行 `run status`。在 handler 入口临时加计数或 stderr 标记，记录执行器在哪一个输入开始真正分派，再恢复正常参数。

**验收**　前三种输入均回填 `invalid_arguments`，状态工具函数未运行。最后一个输入真正进入 handler，结果为 `catalog:ok`。`null` 也不能被误当成零个参数。

**对照原版 DSH**　[`parseArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L99-L106) 解析失败仍保留原始输入，交给工具诊断。课程注册表在工具体前就统一拒绝非法对象。 [Go 主线 03](../../book/03-call.md)

**排查**　用 null 和空对象成对试验。Go 需要检查解码后的空映射，TS 还要单独排除数组。

## 025 数量有整数范围

计算器只接单个字段 `quantity`，其值是闭区间 1–100 内的整数。Go 将 `float64` 直接转 `int` 会截掉小数，因此先比较 `math.Trunc(quantity)`。TS 用 `Number.isInteger` 完成相同检查。

**动手**　接入开篇的 `runTotal`，在两个 CLI 依次运行 `total 0`、`total 1`、`total 100`、`total 101`。再临时把脚本发出的参数字符串改成 `{"quantity":1.5}`，用 `total 3` 走真正的执行器小数校验，最后还原。

**验收**　四个真实边界输入依次产出 `invalid_arguments`、`total:7`、`total:700`、`invalid_arguments`。注入小数时同样回填 `invalid_arguments`，说明 Go 没有把 1.5 截成 1 再计价。

**对照原版 DSH**　追踪 [`validateArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/schema.ts#L474-L481) 怎样从参数声明得到校验规则。1 到 100 是报价工具的业务选择，原版没有全局数量上限。 [Go 主线 03](../../book/03-call.md)

**排查**　仅测试 1 和 100 会漏掉范围外放行。保留 0 与 101 作为两侧对照，再测合法范围内的小数。

## 026 额外字段同样需要行为定义

对 `{"quantity":3,"currency":"CNY"}` 做乘法很容易，但调用者可能以为 `currency` 已经影响计算。校验字段数量，同时校验预期字段存在并且类型正确，这两个条件一起定义严格的对象契约。

**动手**　让脚本模型的总价调用依次发送 `{"quantity":3,"currency":"CNY"}`、`{"currency":"CNY"}`、`{"quantity":"3"}` 和 `{"quantity":3}`，在两端重建后执行 `run 'total 3'`。探测完恢复原脚本。

**验收**　前三个工具结果为 `invalid_arguments`。第一个是多字段，第二个缺预期字段，第三个字段类型错误。第四个得到 `total:21`。Go 与 TS 的 handler 都不把字符串自动转成数字。

**对照原版 DSH**　留意 [`implicit open object root`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/schema.ts#L484-L492) 对根对象的描述。比较本课拒绝多余字段的条件，不能假定原版所有工具都使用封闭对象。 [Go 主线 03](../../book/03-call.md)

**排查**　将合法数量和一个拼错的字段一起送入。若仍成功，查解码器是否悄悄忽略了未知字段。

## 027 找不到工具时回填错误

调用 `missing` 具备合法的调用 ID、类型和参数形状，失败发生在本地工具查找。保留结果的原始 ID 能让模型区分哪条调用失败。把它升级为整个 turn 的异常，模型就没有机会给用户答复。

**动手**　在脚本模型给 `missing-tool` 构造 `call-1`、工具名 `missing` 和 `{}`。运行两端 `run missing-tool`，沿输出检查工具结果之后紧接的事件。

**验收**　`tool.result` 有 `callId: "call-1"`、`code: "unknown_tool"` 和 `text: "unknown_tool"`。第 5 个事件是 round 2 的 `model.request`。脚本模型把结果回显为最终文本，CLI 退出 0。

**对照原版 DSH**　阅读 [`this.source.reject`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L188-L205) 附近的注释，区分注册表明确拒绝和运行到分派才发现未知。课程在查表处直接返回稳定错误码。 [Go 主线 05](../../book/05-policy.md)

**排查**　若找不到工具导致整个进程退出，检查注册表返回的错误有没有转成带原 ID 的工具回复。

## 028 整批调用先校验

遍历校验应发生在第一个工具执行前。若边执行边检查，处理到重复 ID 时第一个 handler 已经运行，后面即使把整个 turn 报错也无法撤回这次执行。校验作用域是一条助手消息中的调用批次。

**动手**　在 Go 的 `validCalls` 用 `map[string]bool` 收集调用 ID，发现空 ID、空函数名、类型不是 `function` 或重复 ID 时返回 false。TS 在 `validateCalls` 用 `Set<string>` 做同样的判断，失败时抛出 `new Failure('invalid_model_response')`。完成后把 `report 3` 中后一调用的 ID 改为 `call-1`，在 dispatch 第一行加入 stderr 标记，再构建运行，最后恢复脚本和探针。

**验收**　两个 CLI 都以 `invalid_model_response` 退出 1。stdout 为空，也没有 dispatch 标记。恢复两个不同的 ID 后，两次执行都能抵达探针，证明探针覆盖到真正的工具入口。

**对照原版 DSH**　[`pending.size`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L131-L145) 在组装下一次 Messages 请求时检查重复或遗漏的 ID。本课更早在执行前检查整批，两个检查保护的副作用不同。 [Go 主线 04](../../book/04-loop.md)

**排查**　让第一项合法、第二项重复 ID。只要第一项留下执行痕迹，就说明批次检查与执行交错了。

## 029 保证结果次序

如果把回填结果存入按名称索引的表，既可能覆盖同名调用，也可能让迭代顺序偏离模型声明。课程直接按 `tool_calls` 的顺序执行，每次将结果追加到消息尾部，输出稳定且可以从事件复原。

**动手**　运行正常的 `report 3`，核对两条结果的 ID。再用两端任一脚本模型做一次局部故障注入，在连接结果正文之前先反转用于连接的那个副本，然后重跑并恢复。

**验收**　正常结果顺序为 `call-1 → catalog:ok`、`call-2 → total:21`，最终回答为 `catalog:ok | total:21`。故障注入时工具事件仍是原序，最终回答变为 `total:21 | catalog:ok`，误差出在第二轮消费顺序。

**对照原版 DSH**　[`commitReady`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L138-L150) 在第一个缺口处停下。课程串行循环自然有序，原版并行完成后要额外保证这条约束。 [Go 主线 12](../../book/12-batch.md)

**排查**　把事件顺序和第二轮消息顺序分开打印。前者正确、终答相反时，重点看回填和脚本拼接的位置。

## 030 从规范追到函数体

这一笔请求现在能分三段核查。模型生成调用信封，运行时先验证整批身份，执行器查工具并验证参数。工具执行后，运行时用原 ID 生成结果消息交回模型。上游有相同的关联职责，但在独立的调度阶段处理作用域、并发和结果写入。

**动手**　用 `run 'report 3'` 手工从请求和结果事件还原两条 tool 消息，再把回填结果与第 02 单元开头的完整请求对照。执行 `npm run lesson -- 02` 和 `npm run lesson -- 01`。最后打开上面的 `BatchSettlement.commit`，在上游找到结果所引用的调用事件和调用 ID。

**验收**　两阶段公开用例通过。两条回填各有一个 `tool_call_id`，顺序与助手声明相同。上游结果在 Session 写入模型可见的工具消息，另外会引用原调用事件序号。课程会话持久化在后续单元实现。

**对照原版 DSH**　跟着 [`tool.execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L333-L354) 从捕获的定义走到真正的函数体。先找出检查取消的那行，再对照课程分派入口。 [Go 主线 13](../../book/13-gate.md)

**排查**　先在调用声明中圈出工具名，再分别找到同名定义与处理函数。只有 schema 而没有 handler 时，第二轮拿不到真实结果。

进阶可继续追踪 [工具图片](../labs/sdk-parity.md#14-让-read_image-的结果回到模型)、[终端输出](../labs/sdk-parity.md#36-从终端数据到工具结果) 和 [宿主审批](../labs/sdk-parity.md#48-一次审批怎样放行工具)。

[上一单元 · 消息与回合状态](02-messages.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 注册、权限与插件装配](04-composition.md)
