# 把 Harness 变成可驱动的进程

[本单元与原版 DSH 的逐步对照](../original-dsh.md#09-用同一组字节跑原版传输层与课程-cli)

前面的 `run` 命令一次取一个 prompt，然后进程退出。假设你在写 IDE 侧的宿主，它需要连续发送请求，收到模型进展，然后关闭进程。这一单元把同一个 App 接到 stdin/stdout，并用两条独立证据验证接口。第一条是同一进程上的 request/response，第二条是模型还没返回时已经到达的通知。

## 实现实验

在仓库根目录开一个练习工作树。教材在主工作树中查看，练习命令在新工作树执行。

```sh
git worktree add -b practice-rpc ../dsh-practice-rpc lesson-05
cd ../dsh-practice-rpc
npm ci
npm run lesson -- 06
```

起点会退出 2，因为入站适配器还没有 `rpc`。目标快照 `lesson-06` 支持在一条 stdin 流上完成 run 和 shutdown。后续的 `lesson-07-start` 验证坏 UTF-8，第二版的 `lesson-08` 加入运行时通知。阶段 06 只需要 App 的 run/replay，阶段 08 会复用同一 transport。

本单元的参考实现是 [Go RPC](../../go/cmd/dsh/rpc.go)、[TS RPC](../../ts/rpc.ts)、[Go 应用层](../../go/harness/app.go) 和 [TS 应用层](../../ts/app.ts)。官方模块入口集中在 [源码索引](../sources.md)。构建和 shell 函数定义见 [本地运行](../../README.md#本地运行)。先把字节、协议、业务拆成三个调用边界。

```mermaid
sequenceDiagram
    participant C as 客户端
    participant R as stdio transport
    participant A as App
    participant M as Model
    C->>R: 发送一整行 JSON 请求
    R->>R: 字节成帧、解析、校验参数
    R->>A: run(prompt, session)
    A->>M: complete(messages)
    M-->>A: assistant
    A-->>R: result 或稳定错误
    R-->>C: 写回对应 ID
```

从实现到绿灯按这三个步骤写。

1. **切帧。** 在 Go 先写 `serve` 的 Scanner，设定上限并保留 IO 错误。在 TS 写 `inputFrames`，按 LF 在原始字节上切，每次只交出一帧。CRLF 去掉尾部一个 CR。对一帧做 UTF-8 校验，交给协议处理函数，这样坏编码只影响一帧。
2. **分派。** 先读 `jsonrpc`、`method` 和 `id`，确认信封有效后再校验参数。调用 `App.Run` 或 `App.Replay`，然后将结果放回原 ID。关机走独立的 `stop` 信号，让输出先完成。
3. **订阅。** 进第 08 阶段后，将 `events:true` 翻译成 Observer，App 每看到一个稳定的执行事件就写一帧。最终响应仍由 serve 写。对客户端来说，进度与结果是两类带关联键的报文。用挂起响应的回环 provider 证明通知确实即时到达。

下面的 Go 片段在 `serve` 内，TS 片段在 `serve` 内做同一个状态转移。完整实现还处理帧上限、输出错误和可选通知。

```go
for scanner.Scan() {
    response, stop := dispatchRPC(ctx, scanner.Bytes(), app, encoder)
    if response != nil {
        if err := encoder.Encode(response); err != nil {
            return harness.Code("rpc_output")
        }
    }
    if stop {
        return nil
    }
}
```

```ts
for await (const line of inputFrames()) {
  const [response, stop] = await dispatch(line, app);
  if (response) await write(response);
  if (stop) return;
}
```

重跑 `npm run lesson -- 06`。先手工发三条输入，证明一条解析失败之后仍能处理下一条请求。可以把最后的 `go_dsh rpc` 改为 `ts_dsh rpc`。

```sh
printf '%s\n' \
  'malformed' \
  '{"jsonrpc":"2.0","id":7,"method":"run","params":{"prompt":"total 2"}}' \
  '{"jsonrpc":"2.0","id":8,"method":"shutdown"}' | go_dsh rpc
```

| 输入 | stdout 中的对应证据 |
| --- | --- |
| 无法解析的文本 | `id:null`，码为 `-32700` |
| `run`，ID 为 7 | `id:7`，`result.text` 为 `total:14` |
| `shutdown`，ID 为 8 | `id:8`，`result:null`，随后进程退出 |

## 081 在 EOF 之前处理第一条消息

stdio 是持续的传输。只使用 `readAll` 会一直等 EOF。父进程等第一条响应再写第二条，双方都等对方时就会阻塞。逐帧实现让请求和响应交替发生。

**动手**　成品运行 `node --test --test-name-pattern 'live RPC reads one frame' tests/contract.mjs`。查看客户端在等第一条回放期间是否调用过 `child.stdin.end()`。

**验收**　测试收到回放时管道仍开着，后面还能送出 shutdown。两个进程各自独立验证。

**对照原版 DSH**　[`drainLines`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L180-L195) 收到换行即可分发。原版允许多条在途消息，入门 Go 客户端只等一个请求。 [Go 主线 15](../../book/15-rpc.md)

**排查**　保持写端打开，等到第一条响应再发送 shutdown。只有关闭输入才看到结果，通常是整段读取或输出缓冲的问题。

## 082 从字节流恢复行

UTF-8 字符和读块的边界可以错开。先找 LF，再对完整帧解码，既可正确拼接多字节字符，也能拒绝非法字节。裸 CR 与 CRLF 不同，前者留在同一帧内。

**动手**　执行 `node --test --test-name-pattern 'malformed UTF-8' tests/contract.mjs`。看 Go 的 `utf8.Valid` 与 TS 的 `TextDecoder` 如何在同一个位置拒绝坏字节。

**验收**　坏 UTF-8 和裸 CR 拼接的两段 JSON 都得到 `-32700`，排在后面的 CRLF 请求仍成功。完全坏掉的输入不会触发模型。

**对照原版 DSH**　[`decoder.end`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L180-L204) 在结束时收齐解码器剩余字节，再尝试拆行。注意课程普通 RPC 与 SDK 对无换行尾帧的约定。 [Go 主线 15](../../book/15-rpc.md)

**排查**　坏行后立即追加合法帧。若后者一起丢失，检查解码错误是否终止了整个读取循环。

## 083 用 ID 关联请求

ID 的类型会影响配对。客户端可能同时生成字符串 `"1"` 和整数 `1`，编码层如果先转字符串就会丢掉区分。Go 保存原始 JSON，TS 保留 JSON 解析产生的值。

**动手**　在上一段 shell 命令中复制 run 行，令两行的 `id` 分别是 `1` 与 `"1"`。对照 [运行时契约](../protocol.md) 的安全整数范围。

**验收**　获得两个文本相同的 result，响应 ID 的 JSON 类型分别为数字和字符串。

**对照原版 DSH**　原版 [`pending`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L126-L149) 保存请求的等待者。课程按原始 JSON 对照单个整数 ID，不接受同样外观的字符串代替它。 [Go 主线 15](../../book/15-rpc.md)

**排查**　用 JSON 解析后的 typeof 比较两个 ID。只比较日志里打印的字符会漏掉字符串与数字的类型变化。

## 084 区分缺省字段和 null

`Object.hasOwn` 与 Go 的 map 查找都能分辨字段有没有出现。字段值为 null 不能用来替代字段存在性判断，否则 `id:null` 的合法请求可能在客户端一直等待。

**动手**　保留 shutdown，送两条 run。第一条省略 id，第二条使用 `"id":null`。若启用回合存储，还可以在后面 replay。

**验收**　只有第二条收到 run 的响应。启用存储时两条都产生已提交记录，通知的静默只约束通信。

**对照原版 DSH**　[`notificationHandler`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L216-L229) 只把字符串和数字当作有 ID 的分支。原版把 null ID 的带方法帧送去通知，课程普通 RPC 会回复它。 [Go 主线 15](../../book/15-rpc.md)

**排查**　检查请求对象是否拥有 id 字段。若用真假值判断，显式 null 和数字 0 也可能被误判为通知。

## 085 选择报错层级

JSON 解析回答「字节是不是 JSON」。协议校验回答「消息是不是请求」。run 还要回答「收到的 prompt 是否可以交给模型」。三个检查的返回码能让调用方直接定位错误。

**动手**　连续传三条 JSON。第一条是数组，第二条的 prompt 是数字，第三条的 prompt 是全空白字符串。

**验收**　三种错误分别为 `-32600`、`-32602`、`-32000`。最后一种的 message 为 `invalid_prompt`，表明已经进入应用调用。

**对照原版 DSH**　从 [`writeError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L232-L243) 找出缺处理器和处理器抛异常的错误码。当前课程还单独区分了参数和解析失败。 [Go 主线 15](../../book/15-rpc.md)

**排查**　按信封、参数、业务输入逐层排查。使用空白字符串才能穿过字符串类型检查，抵达运行时判空。

## 086 把一帧失败局限在当前请求

dispatch 返回一个错误对象供 transport 编码，之后 transport 继续读。如果在 JSON 解析失败时从 serve 返回，调用方会一起丢掉缓冲区里的后续合法请求。

**动手**　运行实验的三行脚本，在合法 run 后再加入一条 `method:"missing"`。把整段 stdin 当成一次批量输入。

**验收**　错误行后仍有 ID 7 的成功结果。未知方法单独返回 `-32601`，关机帧还能收到确认。

**对照原版 DSH**　[`JSON.parse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L207-L216) 忽略语法坏行，课程服务返回解析错误。两者均可继续消费下一条完整帧。 [Go 主线 15](../../book/15-rpc.md)

**排查**　把同一个成功帧分别放在坏行之前和之后。只有后者丢失时，检查错误处理分支里的 return 与 continue。

## 087 让 RPC 复用会话

session 是应用参数。RPC 做词法与参数类型校验之后，把它交给 App。将盘上读写实现在 transport 会造成 CLI 与 RPC 看到不同的历史。

**动手**　对 RPC 进程设置 `DSH_STORE="$(mktemp -d)"`，发送 `run`，在参数里传 `"session":"rpc-demo"`。然后发送 `replay`，在另一个进程也执行 `replay rpc-demo`，两边使用同一 store。

**验收**　两个入口都能读取 revision 1，消息和文本相同。测试入口是 `node --test --test-name-pattern 'live RPC reads one frame' tests/contract.mjs`。

**对照原版 DSH**　追踪 [`getOrCreateSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L361-L374) 如何找到已存在的上下文。课程的 session 参数由 App 在本地存储中查找。 [Go 主线 16](../../book/16-sdk.md)

**排查**　先对照两个进程的 store 绝对路径，再检查 RPC 参数中的 session 和 CLI replay 后的名字是否相等。

## 088 关机响应与退出分两步

如果分派函数直接退出进程，就可能来不及写回应。让它返回停止意图以后，transport 能保证已写完响应，然后再停止读取。

**动手**　在 shutdown 后给同一 stdin 再送一条 `id:9` 的合法 run。比较输出行数，并记录退出码。

**验收**　shutdown 的 result 是 null，ID 9 没有响应。进程退出 0，即使发送方已经把这条额外请求写进管道。

**对照原版 DSH**　[`performShutdown`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L573-L590) 先终止等待、再收拢任务。收到一条关机请求与进程真正退出在时间上有间隔。 [Go 主线 16](../../book/16-sdk.md)

**排查**　收到关机确认后再检查退出状态。若 ID 9 也有响应，检查读取循环是否继续消费已缓冲的下一行。

## 089 订阅运行时事件

进度的关键证据是它在最终答案前可用。第 08 阶段的 `events:true` 会让 server 发没有自身 id 的 `run/event` 通知，原 ID 在 params 的 requestId 里。默认 run 仍只收到最终响应。

**动手**　在实验 run 的 params 中添加 `"events":true`。记录第一条 progress 及最后一条 run 响应。再从成品执行 `node --test --test-name-pattern 'RPC progress precedes' tests/contract.mjs`。

**验收**　第一条通知是 `seq:1`、`turn.started`。挂起测试在回环 provider 还没发出任何响应时就收到 `model.request`，随后才触发进程中断。

**对照原版 DSH**　从 [`session.event`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L221-L231) 观察原版以会话为单位发通知。普通课程 RPC 的 run/event 属于单个请求。 [Go 主线 16](../../book/16-sdk.md)

**排查**　让回环服务继续挂起。若直到放行才收到进度，检查事件是在产生时写出，还是在最终结果里统一遍历。

## 090 对照上游 SDK 的 receipt 与流

课程让同一条 RPC 在执行完成后返回 result，并可选地提前发进度。官方 SDK 的 server 对接 agent 活动和 Session 通知，prompt receipt 与后续活动完成属于不同消息。读源码时先找到谁调用 agent，再找谁派发事件和处理等待。

**动手**　沿下面的固定源码定位 server 对 prompt 的 receipt，再找等待方法如何安排回应与已发送通知。把两者标在时序图上，并对照第 089 课。

**验收**　能指出课程的 result 何时返回，上游 prompt receipt 到达时哪些活动可能还在进行，以及为什么这两个信号需要不同调用协议。 [SDK prompt](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L387) · [SDK wait](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L470) · [运行中的流尝试](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L460)

**对照原版 DSH**　比较 [`messageId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L375-L381) 和 [`whenIdle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L475-L492)，接收输入与等待所有相关工作静止是两次不同的调用。 [Go 主线 16](../../book/16-sdk.md)

**排查**　在时序图上先标请求 ID，再标会话与回合。把 receipt 当作终答，会在模型还被阻塞时错误地宣布完成。

继续用图片拆解同一个收据。把对象落盘、引用入队、SDK receipt、HTTP 开始和回合结束各标在一行。卡住 HTTP 后强杀进程，用另一种语言恢复，确认它从哪一行接手以及怎样找到图片。 [第 16 阶段实验](../labs/sdk-parity.md#11-sdk-图片上传与回放)

[上一单元 · 从 SSE 分片还原助手消息](08-sse.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 双语言验收与扩展练习](10-capstone.md)
