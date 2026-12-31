# 从 SSE 分片还原助手消息

[本单元与原版 DSH 的逐步对照](../original-dsh.md#08-流式协议先分层再比较)

第 07 单元把一个回合接进了 HTTP。现在跟进 200 响应体。第一次收到的 `catalog_` 只是函数名的前半段，`{"quantity":` 也只是参数的前半段。把这些片段直接交给运行时，会得到未知工具或参数错误。适配器要先处理字节和 SSE 帧，再恢复一条完整的助手消息，供运行时校验和执行。

### 实验起点

沿用 [第 07 单元](07-provider.md) 的练习目录。在 main 根目录运行下面两条命令。旧版 `lesson-04` 给出 `echo: hello`，完成流解析后的 `lesson-05` 和 main 都输出 `合`。

```sh
npm run lesson -- 071 --practice ../dsh-practice-provider
npm run lesson -- 071
```

071–074 的分帧实验使用 main 的 [课程契约](../../tests/course-contract.mjs) 中的 `SSE framing`。修改这份夹具后重跑第一条命令，就能用新输入检查练习目录中的两个程序。做完一项恢复该项改动。075–080 在练习目录修改该标签中的 `tests/contract.mjs`，执行 `npm run lesson -- 05`。 [课程索引](README.md)

### 一次响应怎样变成完整的助手消息

下面是第一次 POST 收到的 SSE，来自回环用例，展示为 LF 行尾。每个 JSON 帧和 `[DONE]` 后都有两个换行，第二个换行结束空行。

```text
data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"call-b","type":"function","function":{"name":"catalog_","arguments":"{\"quantity\":"}},{"index":0,"id":"call-a","type":"function","function":{"name":"catalog_status","arguments":"{}"}}]}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"function":{"name":"total","arguments":"3}"}}]}}]}

data: [DONE]

```

| 读到的边界 | 适配器持有的状态 | 运行时和 CLI |
| --- | --- | --- |
| 不完整的字节块 | 尚未形成完整行的字节或文本留待下一次读取 | 等待模型请求 |
| 第一帧空行 | choice 0 已见。槽位 1 暂存 `catalog_` 和 `{"quantity":`，槽位 0 存完整状态调用 | 等待模型请求 |
| 第二帧空行 | 槽位 1 拼出 `catalog_total` 与 `{"quantity":3}` | 等待模型请求 |
| `[DONE]` 自身的空行 | 按槽位 0、1 排序，返回一条 assistant | 校验整批，再执行 `call-a`、`call-b` 并追加回填 |
| 第二次 POST 的文本流结束 | `合` 和 `计` 合成 `合计`，返回无工具的 assistant | 回合完成，`run` 输出一行 JSON |

这段输入里出现两种 index。适配器在 `choices` 数组中选取带 `index:0` 的回答。这个回答里的 `tool_calls[].index` 标识不同的工具调用。即使槽位 1 先出现，排序后也能得到正确执行顺序。

### 双端实现步骤

沿 [Go 流适配器](../../go/harness/deepseek.go) 与 [TS 流适配器](../../ts/deepseek.ts) 实现两个层次。Go 以 Scanner 提取行并验证 UTF-8，TS 用流式 `TextDecoder` 并缓冲到 LF。把 `data:` 后的数据收集到遇见空行为止，多行数据以 `\n` 连接后才解析 JSON。Go 用限长 Reader 和 Scanner 配置约束读取，TS 累计响应字节并检查每行 UTF-8 字节长度。两个适配器以约 1 MiB 的行约束及 8 MiB 响应约束控制缓存。

在完整帧内部，文本片段按出现次序追加。用数字 index 保存工具聚合状态，字段缺失意味着这一帧对它没有更新。下面摘出工具名和参数的合并。

```go
// fragment.Index 已通过 0 <= index < 128 与空值检查。
call := calls[*fragment.Index]
call.Function.Name += fragment.Function.Name
call.Function.Arguments += fragment.Function.Arguments
calls[*fragment.Index] = call
```

```ts
// index 与字段类型已校验，prior 是该槽位的上一次累计值。
const prior = calls.get(index)
const call = {
  id: (prior?.id ?? '') + (id ?? ''),
  type: type || prior?.type || '',
  function: {
    name: (prior?.function.name ?? '') + (fields?.name ?? ''),
    arguments: (prior?.function.arguments ?? '') + (fields?.arguments ?? ''),
  },
}
calls.set(index, call as ToolCall)
```

最后只在见过 choice 0 且收到完整的 `[DONE]` 帧时交付消息。运行时随后检查调用 ID、函数名、类型及 ID 是否重复，registry 到执行前才把参数字符串解为对象。工具列表按 index 排序和调用按 ID 关联各有用途。排序决定执行次序，ID 将工具结果连回下一轮请求里的调用声明。

在测试中从有工具调用的响应去掉 `[DONE]` 帧，即使两个函数的字段都已经收齐，两端仍返回 `provider_stream`。此时 `Complete/complete` 还没有交付助手消息，工具未执行，回环服务也收不到第二次 POST。第 078 课用相同边界检查局部文本被截断时的行为。

### 固定上游对照

- 上游 `parseSse` 把字节交给 `TextDecoderStream` 和 `EventSourceParserStream`，验证 JSON 中的 `type` 与可选的 SSE event 名一致。注释心跳更新空闲计时。课程使用 data-only 的 Chat Completions 夹具，忽略注释和 event 等非 data 字段。 [parseSse](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L8-L27)
- 上游 `translate` 要先收到 `message_start` 才能开内容块。工具参数的 `partial_json` 累积在已打开的块内，通常在 `message_stop` 才验证完整 JSON，再报告 usage 和 finish。上游 EOF 早于 `message_stop` 会产生 `STREAM_CLOSED`。课程直接累积 `delta.tool_calls`，以 `[DONE]` 交付聚合后的消息，参数 JSON 由 registry 验证，截断使用 `provider_stream`。 [translate 开始态](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L111-L149) · [`partial_json`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L83-L88) · [`message_stop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L151-L179)
- 上游 `AssistantStreamAttempt.push` 在 attempt 内同时累计、组装、发布带序号的 chunk，`settle` 在持久化事件写入成功后再发结束帧。课程的 `run` 终端接缝拿到回合结果后只写一行 JSON。 [push 与 settle](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/assistant-stream.ts#L60-L97)

沿其他 provider 包继续阅读可看 [源码索引](../sources.md)。

## 071 让 UTF-8 字符跨输入块

汉字 `合` 的 UTF-8 编码是 `E5 90 88`。第一次写入 `E5 90`，第二次从 `88` 开始。按读取块分别解码，可能在拼接前就丢失这个字符。Go 按行取字节再做 UTF-8 校验，TS 让同一个 decoder 把未完成的字节保留到下次 decode。

**动手**　在 main 运行 `npm run lesson -- 071`，找到夹具在 `prefix.subarray(0, -1)` 处切字节的位置。

**验收**　两端回环结果都是 `合`，无替换字符。回调写入的前缀在最后一个 UTF-8 字节前截断，正确性不依赖这两次 write 如何落到网络读取块。

**对照原版 DSH**　[`TextDecoderStream`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13-L20) 先解码字节再交给事件解析器。课程 Go 用按行收集的字节，断在汉字内部时应等后续输入。 [Go 主线 07](../../book/07-stream.md)

**排查**　检查切点两侧的十六进制字节。字节合起来完整却出现替换字符时，查 decoder 是否每次读取都重新创建。

## 072 在空行处完成 SSE 事件

下面同一个对象占两行 data。第一行只打开了 choices 数组，不能单独做 JSON 解析。拼回时在两行间保留换行，JSON 把这个位置识别成空白。若在 JSON 字符串值内部任意拆 data 行，换行就成了字符串中的原始控制字符。

```text
data: {"choices": [
data: {"index":0,"delta":{"content":"合"}}]}

data: [DONE]

```

**动手**　在 main 的 `SSE framing` 用例把第二个 `data:` 前改成两次换行，强制先提交第一行。将断言暂改成检查每端都返回 `{ status: 1, body: null, code: 'provider_stream' }`，运行用例后恢复单次换行和原来的成功断言。

**验收**　两次换行使第一帧成为不完整 JSON，两端得到 `provider_stream`。单次换行会把两行合为一个帧，输出 `合`。

**对照原版 DSH**　[`EventSourceParserStream`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L8-L18) 以完整事件为交付单位。课程扫描器自己处理空行，注意最后一段没有空行时会怎样。 [Go 主线 07](../../book/07-stream.md)

**排查**　把空行标在纸上再数事件。两个 data 行之间多一个空行会让解析器提前拿到半个数组。

## 073 用同样的分帧逻辑消费 LF 与 CRLF

若按 LF 切 `\r\n\r\n`，空行最初看起来是一个 `\r`。Go 默认的扫描行规则去掉行末 CR。TS 在比较空行、判断 data 字段之前显式去掉一个行末 CR。两端都能得到正确的帧边界。

**动手**　在 main 把 `SSE framing` 夹具中的所有 `\r\n` 逐一替换成 `\n`，运行一次，然后改回去再运行一次。

**验收**　CRLF 和 LF 两次都返回相同 `text` 及事件数组，且都只有一次模型请求。

**对照原版 DSH**　[`parseSse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13-L21) 把行尾处理交给事件库。课程两种实现分别拆行，LF 与 CRLF 需要用同一组字节夹具验证。 [Go 主线 07](../../book/07-stream.md)

**排查**　只有 CRLF 失败时，检查空行比较前是否仍留有回车。只处理正文末尾的回车会漏掉帧分隔符。

## 074 区分心跳字段和业务数据

夹具在 JSON 前送 `: keepalive` 与 `id: 7`。这两行有协议用途。课程只收集字段名匹配 data 的行，状态心跳和事件 ID 无需存入助手消息。若粗略把所有冒号后的内容都交给 JSON 解析，心跳就可能污染第一个帧。

**动手**　在 main 的 `SSE framing` 用例给首帧再插入 `event: fixture\r\n`，并保持原有的注释与 ID，重跑该用例。

**验收**　课程两端都只从两行 data 得到 `合`。能解释上游 `parseSse` 为什么还要在 frame.event 存在时检查它与 JSON type 的关系。

**对照原版 DSH**　在 [`onComment`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13-L18) 圈出心跳回调。原版注释能延长空闲等待，课程忽略它们，不应让注释变成回答。 [Go 主线 07](../../book/07-stream.md)

**排查**　插入注释后正文改变时，检查是否错误地把每一行冒号后的内容都加入了 data 缓冲。

## 075 按到达顺序追加回答文本

第二轮响应的 `合`、`计` 分别在两帧里。若用赋值覆盖累计文本，最后只能得到 `计`。Go 用 Builder 追加，TS 把片段放进数组，在 `[DONE]` 时连接。

**动手**　在练习树的 `HTTP sends schemas` 用例，把第二轮的两个文本片段交换次序，并更新该用例的最终文本期望，重跑测试。

**验收**　两端得到 `计合`。工具结果仍按 `call-a`、`call-b` 排序，表明文本累计只依赖这一轮自己的帧顺序。

**对照原版 DSH**　[`text_delta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L66-L73) 累加块内文字并向外产出增量。课程普通 CLI 完成后才一次写出全部回答。 [Go 主线 07](../../book/07-stream.md)

**排查**　交换文本片段后内容没变化时，检查模拟服务实际走的是不是第二轮分支。首轮只发工具调用。

## 076 按工具 index 处理交错到达

首帧先包含槽位 1，再包含槽位 0。第二帧只补槽位 1。若合并逻辑只记住上一条调用，后来的 `total` 会接到最近记录的 `catalog_status` 上。以 index 查找状态的 map 让两个工具各自拼接。

**动手**　跑 `HTTP sends schemas` 用例，在第一帧中交换两个工具片段的数组位置，保留各自原有 index，再跑一次，双方用同一事件顺序断言。

**验收**　两次都是 `call-a → catalog:ok`，随后 `call-b → total:21`。槽位 index 决定这对调用的执行顺序，`callId` 保持模型给出的原值。

**对照原版 DSH**　[`deltaChunk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L136-L150) 先按块编号找到已打开的块。课程按工具编号合并，缺失编号不能一律解释成 0。 [Go 主线 07](../../book/07-stream.md)

**排查**　保持第一次到达的槽位为 1。若总价先于状态执行，查收集器最后是按插入顺序还是按数值 index 取出。

## 077 在执行前解码完整参数

`{"quantity":` 和 `3}` 单独解析都会失败。连接为 `{"quantity":3}` 后才有完整对象。把第二段改成 `0}` 时仍是合法 JSON，对照工具的数量下限会得到业务层的参数错误。

**动手**　在练习树的 `HTTP sends schemas` 用例将槽位 1 的第二个 arguments 从 `3}` 改成 `0}`。将默认权限下的第二个结果及下一轮工具消息的内容期望改为 `invalid_arguments`，重跑用例。

**验收**　流解析仍成功。总价调用产生 `tool.result.code:"invalid_arguments"`，第二轮请求可看到该错误。最终文本仍为回环夹具固定返回的 `合计`。

**对照原版 DSH**　[`partial_json`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L83-L88) 先拼出工具参数增量，[`parseArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L99-L106) 才处理参数。单个碎片不完整是正常现象。 [Go 主线 07](../../book/07-stream.md)

**排查**　将参数末尾换成合法 JSON 里的 0。若整条流被拒绝，检查业务范围校验是否跑到了流解析层。

## 078 用终止帧决定是否交付助手消息

响应体 EOF 可能是对端断线。即使先收到了完整文本帧，只要终止标记没到，运行时就收不到助手消息。另一个边界是 `[DONE]` 本身也必须由空行提交。

**动手**　在练习树的 `rejects HTTP failure` 用例，把 `truncated` 分支的响应改成 `data: {"choices":[{"index":0,"delta":{"content":"未完"}}]}\n\n`，运行一次。然后在同一个响应后追加 `data: [DONE]\n\n`，将截断用例的期望改为成功再运行。

**验收**　第一轮实验退出 1、stdout 为空，稳定错误为 `provider_stream`。补齐终止帧后成功，文本为 `未完`。只补上 `data: [DONE]\n` 仍失败。

**对照原版 DSH**　沿 [`message_stop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L163-L179) 找缺少结束事件的错误分支。原版需要完整块和停止原因，课程还会检查专用的 DONE 终止帧。 [Go 主线 07](../../book/07-stream.md)

**排查**　收到内容却迟迟不交付时，分别数终止标记和它后面的换行。最后一行有文字并不保证最后一帧已被提交。

## 079 在完整流中拒绝失败的结束原因

`[DONE]` 只说明传输完整。choice 0 若发送 `finish_reason:"length"`，文本可能在长度上限处截断，工具参数也可能只拼到一半。课程允许缺省结束原因、`stop` 和 `tool_calls`，对其他非空原因报错。

**动手**　在练习树回环服务的文本分支使用 `data: {"choices":[{"index":0,"delta":{"content":"未完"},"finish_reason":"length"}]}\n\ndata: [DONE]\n\n`。断言 `status:1` 及 `provider_stream`，随后把原因改成 `stop` 并断言成功。

**验收**　同样的文本和终止帧在 `length` 时失败，在 `stop` 时输出一行含 `未完` 的 JSON。这个测试将响应结束原因和传输截断区分开。

**对照原版 DSH**　比较 [`stopReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L97-L109) 和 [`max-tokens`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L564-L569)，原版可把长度上限交给回合层，课程简化路径会报流错误。 [Go 主线 07](../../book/07-stream.md)

**排查**　保留完整终止帧，只替换 finish_reason。若两种响应都成功，说明传输完成掩盖了输出被截断。

## 080 从模型的流追到终端输出

回环服务分两次发送文本，adapter 把完整助手消息交给循环。循环看到工具列表为空时记录 `turn.completed`。一路返回应用后，CLI 的 `run` 分支才写结果。上游提供逐 chunk 的通知并按 attempt 管理完成状态，因此能从 live 帧里观察模型生成进度。

**动手**　在回环用例启用两段文本，用 `asyncCli` 检查整个 stdout 能作为一个 JSON 对象解析，确认内部事件依次是 `turn.started`、`model.request`、`turn.completed`。对照上游 `AssistantStreamAttempt.push` 和 `settle`。

**验收**　文本仍是两段拼接结果。终端的对象中只有三个回合事件，上游的 chunk 帧则在结束帧之前逐条发布。

**对照原版 DSH**　[`live.push`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L470-L479) 在每个块到达时更新现场。对照课程的事件输出，区分模型流、运行进度和最终回答。 [Go 主线 08](../../book/08-trace.md)

**排查**　对比 HTTP 的片段数、最终正文长度与回合事件数。若每个片段都触发一次模型请求，检查循环在哪一层重入。

继续运行 `npm run lesson -- 35`。在一个工具往返里分别读两条 `assistant/message.usage`，把 12 和 16 加成整轮的 28。再看一个先遇到 HTTP 429、后来成功的回合。重试有用量，首次请求缺少用量，整轮结果只输出回合编号。 [整轮用量实验](../labs/sdk-parity.md#30-从持久事件核算整轮用量)

运行 `npm run lesson -- 36` 后再读同一笔重试。会话累计会计入已报告的重试用量。把工具续步挂起，分别读整轮结果和会话累计，验证 `turn/end` 的到达对这两个投影各自有什么影响。 [会话用量实验](../labs/sdk-parity.md#31-会话累计用量与样本替换)

[上一单元 · 把 Prompt 送进 HTTP provider](07-provider.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 把 Harness 变成可驱动的进程](09-rpc.md)
