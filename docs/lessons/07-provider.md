# 把 Prompt 送进 HTTP provider

[本单元与原版 DSH 的逐步对照](../original-dsh.md#07-请求体如何进入-provider)

前一阶段已经能读回历史，模型仍由本地脚本生成。给 `lesson-04` 配置 `DSH_PROVIDER=deepseek` 和回环地址，运行 `report` 仍得到 `echo: report`。把一次模型请求接到 HTTP 后，回环服务应收到两次 POST。第一次发用户消息和工具目录，回环服务回传两条工具调用。运行时把结果放回消息序列，第二次请求才得到最终文本 `合计`。两次都用同一个 provider 实例。

### 实验起点

从仓库根目录创建练习目录。门禁会启动监听 `127.0.0.1` 临时端口的假模型，并为子进程构造隔离环境。

```sh
git worktree add -b practice-provider ../dsh-practice-provider lesson-04
npm --prefix ../dsh-practice-provider ci
npm run lesson -- 065 --practice ../dsh-practice-provider
npm run lesson -- 065
```

起点的 `HTTP sends schemas` 用例显示 `echo: report` 与预期 `合计` 不符。最后一行在 main 上运行同一用例。要修改练习树自己的 HTTP 夹具，请先进入 `../dsh-practice-provider`，修改后运行 `npm run build` 和下面的命令。第 08 单元补齐流解析后再跑整套第 05 阶段门禁。

```sh
node --test --test-name-pattern 'HTTP sends schemas' tests/contract.mjs
```

历史标签的回环用例和服务都在 `tests/contract.mjs`。main 将服务抽到 [CLI 夹具](../../tests/cli-fixture.mjs)，用例在 [共享契约测试](../../tests/course-contract.mjs)，阶段与小课编号的关系见 [课程索引](README.md)。所有以下实验都用固定目录和回环服务。

### 先规定请求的形状，再接传输

状态权限下，第一次 POST 的路径为 `/chat/completions`，请求体如下。默认权限下，`tools` 末尾另有 `catalog_total` 的 schema。

```json
{
  "model": "test-model",
  "messages": [{ "role": "user", "content": "report" }],
  "tools": [{
    "type": "function",
    "function": {
      "name": "catalog_status",
      "description": "Read the catalog status",
      "parameters": { "type": "object", "properties": {}, "additionalProperties": false }
    }
  }],
  "stream": true,
  "thinking": { "type": "disabled" }
}
```

请求头带 Bearer 鉴权、`Content-Type: application/json` 和 `Accept: text/event-stream`。回环夹具即使只看到状态定义，也照旧返回 `call-a` 和 `call-b`，以便在真实网络接缝验证模型提出超出目录的请求会怎样。

| 时间 | 请求 `messages` 的尾部 | 响应与下一步 |
| --- | --- | --- |
| 第一轮 POST | `user` | 收到助手的 `catalog_status`、`catalog_total` 两条调用，按顺序执行 |
| 第二轮 POST | `user → assistant → tool → tool` | `call-a` 回填 `catalog:ok`，`call-b` 在默认配置回填 `total:21`，在 status-only 配置回填 `tool_denied` |
| 回合结束 | 模型回复 `合计`，没有工具调用 | 运行时记录 `turn.completed`，应用返回一次 CLI 结果 |

### 双端实现步骤

在 [Go 启动入口](../../go/cmd/dsh/main.go) 的构造路径使用同一个 `Model` 接口，在 [TS 启动入口](../../ts/cli.ts) 选择同样签名的实现。配置校验先于 IO。给 `DeepSeek` 保存已校验的 endpoint、model 和凭据。Go 把 `Complete` 的 context 传给请求，TS 在调用 fetch 时设置超时。模型选择只发生一次，回合循环在每轮交付当时的消息和工具定义。

下面是发出请求前的关键代码，端到端实现见 [Go HTTP adapter](../../go/harness/deepseek.go) 与 [TS HTTP adapter](../../ts/deepseek.ts)。

```go
// client 配置 20 秒总期限，CheckRedirect 返回 http.ErrUseLastResponse。
req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
if err != nil {
    return Message{}, Code("invalid_config")
}
req.Header.Set("Authorization", "Bearer "+d.key)
req.Header.Set("Content-Type", "application/json")
req.Header.Set("Accept", "text/event-stream")
```

```ts
response = await fetch(this.endpoint, {
  method: 'POST', redirect: 'manual', signal: AbortSignal.timeout(20_000),
  headers: { Authorization: 'Bearer ' + this.key, 'Content-Type': 'application/json', Accept: 'text/event-stream' },
  body: JSON.stringify({
    model: this.model, messages, ...(tools.length ? { tools } : {}),
    stream: true, thinking: { type: 'disabled' },
  }),
})
```

JSON 序列化成功后发送 POST。收到响应对象后先检查状态，成功才把 body 交给下一单元的 `readAssistant`。Go 用 `defer resp.Body.Close()` 释放响应体。TS 对非成功状态取消 body，成功响应的读取器由帧解析器在结束时清理。

把假模型切换到 HTTP 429，它可能送任意网关正文。若直接拆 SSE，429 会被误判成没有 `[DONE]` 的流错误。先判状态后，CLI 以 1 退出且 stdout 为空，stderr 只有 `provider_http`。连接或发送失败走 `provider_transport`，已经拿到成功响应后读流失败走 `provider_stream`。当前 adapter 每次 `Complete/complete` 自己发一个请求，错误直接传回运行时。

### 固定上游对照

- `DeepSeekAdapter.prepareCall` 先解析连接和模型信息，给本次调用返回绑定连接的 stream。`request` 在发 POST 前序列化消息、准备扩展和凭据。上游用 `messagesApiRoot` 将默认版本补为 `/v1`，POST 目标为 `/v1/messages`，流用 Messages 协议。课程对传入的基址追加 `/chat/completions`，模型名由 `DSH_MODEL` 提供。 [prepareCall](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L50-L58) · [messagesApiRoot](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/messages-api.ts#L9-L17) · [request 发出 POST](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L126-L178)
- 上游 `serialize` 把助手调用变成 `tool_use` 块，把内部 tool 角色的结果写入 user 角色下的 `tool_result`，并检查 ID 配对。上游工具声明使用 `input_schema`，thinking 由推理 effort 决定。课程发送 Chat Completions 的 `role:"tool"`、`tool_call_id` 和 `function.parameters`，本章固定关闭 thinking。 [助手调用的序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L27-L38) · [工具结果与请求配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L118-L167)
- 上游 `generate` 用空闲计时器监测响应，`parseSse` 收到完整事件及注释心跳都会唤醒它，消费者提前结束也会中止请求。课程给一次 HTTP 生命周期固定 20 秒，持续收到数据也会用完这个时间。 [generate](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L70-L93) · [parseSse 活动回调](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13-L16)

其余包见 [源码索引](../sources.md)。

切到 SDK 版 Messages 后，同一个 `system/message` 在会话里先于用户消息。Flash 会把变更移到这条用户消息之后，Pro 会把它合并进顶层 `system`。做第 21 阶段实验时，分别查看磁盘事件和两种路由的请求体，标出在哪个函数中改变了位置。 [系统提示的双路由实验](../labs/sdk-parity.md#16-系统提示路由投影与压缩重建)

## 061 在启动时选择 provider

`scripted` 和 `deepseek` 都接收完整消息和本轮工具定义。将 provider 名的选择留给启动入口，第二轮工具回填继续走同一个 `Model` 对象，自动化测试可以独立替换下游。

**动手**　在两端启动入口实现或定位三段分支。在构建目录用 `DSH_PROVIDER=typo` 执行两端的 `run hello`，随后以 `DSH_PROVIDER=scripted DSH_STORE=` 重试。

**验收**　第一组退出 1，stderr 为 `invalid_config`，stdout 为空。第二组退出 0，结果为 `echo: hello`。

**对照原版 DSH**　[`prepareCall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L50-L58) 先取得连接并检查模型，再给出流入口。本课按环境选择，原版可在请求准备阶段重新解析路由。 [Go 主线 06](../../book/06-http.md)

**排查**　若 typo 仍能回显，检查启动分支是否把任意陌生字符串都落到了 scripted。再用合法值验证默认模型能工作。

## 062 让测试输入决定 HTTP 的 model 字段

模型名称来自部署环境，适配器负责把它原样放到 HTTP 请求体。例如测试服务接受 `test-model` 与 `catalog-fixture-v2`。把值改一处并让接收端断言新值，就能识别任何客户端硬编码。

**动手**　在练习树用 `withModel` 将 `DSH_MODEL` 改为 `catalog-fixture-v2`，仅修改对应请求断言的期望值，跑本章的 `HTTP sends schemas` 用例。

**验收**　两端发出的每轮请求都包含 `model:"catalog-fixture-v2"`。工具序列和最终文本仍是默认用例里的值。

**对照原版 DSH**　在 [`options.model`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L151-L158) 找到 model 的最后来源。原版还会结合模型信息选择输出上限，课程测试把名字固定为合成值。 [Go 主线 06](../../book/06-http.md)

**排查**　只改环境里的模型名，保留 prompt。首轮变了、续轮没变时，沿第二次构造请求的位置查默认值。

用 SDK 做一次换路由恢复。把 `request/header.config` 与接收端的 `model`、`max_tokens` 和推理字段并排核对，标出哪些来自初始化、哪些来自前次会话、哪些由适配器补全。 [请求头实验](../labs/sdk-parity.md#15-请求头生成参数与请求序列)

## 063 保留基址路径和动态端口

测试服务通常由系统分配端口，代理还可能挂在 `/v1`。对于 `http://127.0.0.1:<port>/v1/`，实现先验证 URL，再去除尾部斜杠添加 API 路径。若用以 `/` 开头的绝对路径覆盖 pathname，前缀就会丢失。

**动手**　在练习树修改 `withModel` 生成的 `DSH_BASE_URL`，在动态端口后追加 `/v1/`。把 `req.url` 的期望值改为 `/v1/chat/completions`，重跑 HTTP 用例。

**验收**　回环服务实际收到的 method 为 `POST`，path 完整，调用依然落在测试分配的端口。

**对照原版 DSH**　[`messagesApiRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/messages-api.ts#L14-L17) 处理已有版本路径，[`fetch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L150-L154) 追加资源名。对比本课显式拼接的 chat/completions，避免重复路径。 [Go 主线 06](../../book/06-http.md)

**排查**　同时观察端口和路径。端口正确而 /v1 消失时，先检查用绝对路径解析相对 URL 的地方。

## 064 在回环接收端验证鉴权和请求体

body 是业务协议，应该能够随模型和消息变化。凭据只参与请求头。测试夹具可以用布尔值确认头已写入，并检查 body 顶层字段，测试失败时也只显示真假。

**动手**　在练习树的 `withModel` 中，给记录对象加布尔成员 `authOK`，计算 `req.headers.authorization === 'Bearer ' + env.DEEPSEEK_API_KEY`。断言 `authOK` 为 true，并检查本用例的 body 顶层键恰为 `model,messages,tools,stream,thinking`。

**验收**　两端的回环请求都通过检查。失败输出可以定位头缺失或 body 键改变，输出里只需一个布尔值和键名。

**对照原版 DSH**　看 [`auth.headers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L150-L164) 的合并顺序。课程回环端只断言认证是否按预期出现，原版还装配额外的协议头。 [Go 主线 06](../../book/06-http.md)

**排查**　鉴权不通过时只记录布尔结果。再比请求体顶层键，区分请求头没装上和正文组装错误。

## 065 解释同一个 prompt 为什么会发两次

用例的用户输入只有 `report`。第一轮的请求尾部是用户消息。第二轮保留这条消息，并扩展出带两条调用的 assistant、两个 tool。单看用户文本，会把这两次调用误当成重试。消息结构表明第二次 POST 是同一回合中的下一次模型决策。

**动手**　在 HTTP 用例中对第一轮断言 `messages.map(m => m.role)` 为 `['user']`，第二轮断言为 `['user','assistant','tool','tool']`。

**验收**　Go 和 TS 都满足两组角色顺序。第二轮的 `messages[0].content` 仍是 `report`。

**对照原版 DSH**　跟着 [`adapter.requests`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L511-L520) 确认第二份请求含工具结果。重试可能再次发送相同信息，工具回环则增加了新证据。 [Go 主线 04](../../book/04-loop.md)

**排查**　两端一起跑会收到四个请求。按消息长度分组，避免假设相邻到达的两个请求一定属于同一个进程。

## 066 用状态权限缩小传到 HTTP 的工具目录

启动时得到的 registry 负责选可见工具，HTTP 代码只接收选择结果。用例里 status-only 路径的第一轮请求省去总价 schema，但假模型依然回传总价调用。接收端和运行结果分别给出目录与执行的证据。

**动手**　在 `HTTP sends schemas` 子测中让受限调用同时断言请求里的 `tools.map(t => t.function.name)` 和 `tool.result` 事件里的 `code`。

**验收**　受限请求的数组等于 `['catalog_status']`。对应的总价结果带 `tool_denied`，转成第二轮的内容仍是 `tool_denied`。

**对照原版 DSH**　[`projectToolSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L143-L150) 先限制声明，[`canonicalHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L644-L652) 再装入请求。核对 HTTP 时应检查真正发出的清单。 [Go 主线 05](../../book/05-policy.md)

**排查**　工具列表里只有状态工具却仍算出了总价，说明模型侧筛选生效了，继续查执行侧的授权判断。

## 067 让请求模式和消息模型匹配

课程的助手消息保存文本及函数调用。第二轮重发这条消息时，内部结构没有推理片段字段。请求体显式设 `thinking.type:"disabled"`，因此回环夹具只需要实现文本及函数的测试响应。上游支持 reasoning block 和签名，序列化路径也对应增加了字段。

**动手**　在 HTTP 用例里找到对每个请求的 `thinking.type` 断言，再检查 `serialize.assistant` 的 `reasoning` 分支以及课程两端的 `Message` 定义。

**验收**　回环服务两轮都收到 `disabled`。能从固定上游源码指出 thinking 块及可选签名的来源，并确认课程传送的 JSON 只有本章示例所需的消息字段。

**对照原版 DSH**　原版 [`reasoningEffort`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L147-L158) 依据请求和路由选择推理设置。本课 deepseek 使用固定值，通用 chat-completions 则省略专有参数。 [Go 主线 06](../../book/06-http.md)

**排查**　先看两轮请求的模式，再看助手消息可保存的字段。只切换模式无法补回上一轮未保存的推理内容。

做完本课后运行 `npm run lesson -- 39`。用同一个包含 13 个字符的持久回复复跑下一次请求。让原始流的首个完成块内容为 `abcd`，会比未改写组多 3 个估算 token，触发提前压缩。比较两个回环请求的 `max_tokens`、压缩标记和新用户消息出现的位置。 [原始回复与请求估价实验](../labs/sdk-parity.md#34-从原始回复重建压缩基准)

## 068 给一次外部调用设时间边界

总轮数只计模型请求次数，无法限制第一次 POST 等待半天。课程把请求发送和响应读取放在同一个 20 秒期限内。响应头迟迟未到，fetch 或 `Client.Do` 先失败。若已收到 200，再在半途超时，读流会失败。

**动手**　在练习树将两端 HTTP 期限暂改成 250 毫秒，把回环 handler 暂改为等 1 秒才写成功响应。重新构建，运行该回环用例并检查子进程结果，随后还原期限及夹具。

**验收**　两端都在服务写头前退出，得到 `provider_transport`。把回环服务改成先用 `res.flushHeaders()` 发 200，再延迟写帧，相同超时改为 `provider_stream`。

**对照原版 DSH**　[`idleWatchdog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L72-L85) 在流有活动时刷新看门狗。普通 Go 请求的总限时不会因收到心跳而重置。 [Go 主线 07](../../book/07-stream.md)

**排查**　将写响应头的动作移到延迟之前。错误随之改变时，说明期限覆盖了读取正文，记录失败发生在收到响应头之前还是之后。

## 069 给 HTTP 错误一个稳定的 CLI 表示

429 已经证明 HTTP 连接建立且接收到了拒绝。状态对应 `provider_http`，保留这个分类比尝试从任意网关正文解释模型错误更直接。外层应用只得到稳定错误码，调用这笔回合的进程可以据此处理失败。

**动手**　构建后运行 `node --test --test-name-pattern 'rejects HTTP failure' tests/contract.mjs`，找到发送 429 的分支和最后的三项结果断言。

**验收**　对应 429 用例的子进程结果是 `{ status: 1, body: null, code: 'provider_http' }`。相同用例的 200 异常流会是 `provider_stream`。

**对照原版 DSH**　[`response.ok`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L164-L178) 先判断 HTTP 再进入事件流。原版保留结构化错误，本课 CLI 用固定错误码避免透传正文。 [Go 主线 06](../../book/06-http.md)

**排查**　把状态码改成 200，保留坏正文。若错误仍归为 HTTP 状态失败，检查代码是否在读取状态前就尝试了解码。

沿 SDK 图片路径复查同一个 429。把 Files 上传的有限重试和 Messages 连续拒绝两代文件 ID 的处理画在同一条时序上，标出哪一次再次发 HTTP，哪一次向调用者报告 `provider_http`。 [第 17 阶段实验](../labs/sdk-parity.md#12-files-api-上传复用与失效)

再用 `npm run lesson -- 33` 区分普通限流和 Files 配额不足。记录合成库存的两页游标、被回收的文件和下一次请求内的 Files ID。将配额保持不足时，核对 Messages 如何改用内联图片。 [第 33 阶段实验](../labs/sdk-parity.md#28-原版的-files-配额恢复)

用 `npm run lesson -- 34` 观察两种本地重启。遇到仍有效的文件时，先从索引取 ID，直接发 Messages。模拟服务拒绝同一个 ID 时，按旧 ID 精确删除那一代映射，然后重新上传。记录索引里的作用域、变体 ID 和文件 ID 在替换前后的变化。 [第 34 阶段实验](../labs/sdk-parity.md#29-原版的-files-租约磁盘索引)

## 070 在第二轮请求里给结果保留原始调用 ID

第一轮给状态调用 `call-a`、总价调用 `call-b`。即使两个工具都返回普通文本，下一轮也能用这两个键消除歧义。把第二条结果误写成 `call-a` 会让总价结果失去归属。

**动手**　在 `HTTP sends schemas` 用例对照第一轮响应脚本和第二轮请求底部两条消息。临时在练习树的运行时统一写成 `call-a`，重新构建运行用例，再恢复运行时代码。

**验收**　正确结果依次是 `call-a → catalog:ok`、`call-b → total:21`。错误版本的 HTTP 断言会指向第二个 `tool_call_id`，即使两条结果文本仍正确。

**对照原版 DSH**　在 [`pending.delete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L132-L146) 找出结果如何匹配并移除待处理调用。原版 Messages 用工具块，本课用 tool_call_id。 [Go 主线 06](../../book/06-http.md)

**排查**　保留两个正确结果但交换引用 ID。若测试仍通过，断言只覆盖了正文，还应逐项比较第二轮的 tool_call_id。

[上一单元 · 持久化边界与并发](06-journal.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 从 SSE 分片还原助手消息](08-sse.md)
