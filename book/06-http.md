# 06 把同一段对话装进 HTTP 请求

到这里模型还是一个本地函数。你打算接入远端，给 `Loop` 加 URL、请求头和 JSON 拼接吗？先看第 2 章的接口。循环只依赖一个 `Complete` 方法。只要新类型实现它，原来的预算、权限和历史逻辑就都能保留。

本章只走出站方向。用标准库 `httptest` 起一个只在本机监听的服务，让它从对面检查你发出的字节。响应的读取留到下一章。全程无需填写凭据。

## 1　从服务端得到失败证据

```sh
go run ./cmd/learn 06
go test -v ./_work -run '^Test06'
```

起点 `_work/06_http.go` 已经能把请求发出去。服务端能读到三条消息，也看到了唯一允许的 `catalog_total`，却会报“检查 tool_calls.function.arguments 和结果的 tool_call_id”。先用手指沿着 `06_http_test.go` 里 `in` 的三个元素走。

```text
user        total 3
assistant   Calls[0] = {ID:call-2 Name:catalog_total Args:{"quantity":3}}
tool        ReplyTo:call-2 Text:total:21
```

本次为突出配对，只取 `reportCalls()[1:]`。它保留原先的 `call-2`。如果编码时按数组下标重编号，第一个元素会变成 `call-1`，结果就失去了对应的提问。

## 2　给外部协议单独建类型

看看 `Message` 和 `wireMessage` 的差别。一个是循环内部的笔记，一个是对方能理解的格式。课程选择先实现 Chat Completions 的一个小子集。目标 JSON 中最容易读错的是引号。

```json
{
  "role": "assistant",
  "content": "",
  "tool_calls": [{
    "id": "call-2",
    "type": "function",
    "function": {"name": "catalog_total", "arguments": "{\"quantity\":3}"}
  }]
}
```

`arguments` 的外层类型是字符串，字符串里装着一段 JSON。Go 的 `json.RawMessage` 直接参与序列化会嵌入一个对象。把字节转成 `string`，再让最外层的 `json.Marshal` 转义一次。手写反斜杠会多转一层。

在 `encode` 里先把 `ReplyTo` 映到带 `json:"tool_call_id,omitempty"` 标签的字段，再在同一条助手消息下逐个放入工具请求。先不打开参考答案，用下列循环替换起点的 `for`。

```go
for i, m := range in {
    out[i] = wireMessage{Role: m.Role, Content: m.Text, ReplyTo: m.ReplyTo}
    for _, c := range m.Calls {
        out[i].Calls = append(out[i].Calls, wireCall{
            ID: c.ID, Type: "function",
            Function: function{Name: c.Name, Arguments: string(c.Args)},
        })
    }
}
```

重新运行 `go test -v ./_work -run '^Test06'`。确认第三条消息能用 `call-2` 指回第二条。再把 `ReplyTo` 置空，观察 `omitempty` 怎样让整个字段消失。

## 3　沿着真正的 IO 顺序读完适配器

先读 `HTTPModel.Complete`，在以下四个点各停一次。

1. `Policy.Visible()` 决定描述哪些工具。`quantity` 类型、上下界和必填字段写在定义里。即使对方收到了定义，第 3 章的校验仍要保留。
2. `json.Marshal(payload)` 负责把一次请求编码完整。到这一步尚未访问网络。`http.NewRequestWithContext` 接过第 1 章一路传来的取消信号。
3. `Client.Do` 可能取得 HTTP 连接并收到 503，此时 Go 的 `err` 仍可能为 `nil`。所以测试把地址切换到 `/busy`，检查能否得到固定的 `provider_http`。错误正文不会成为用户输出。
4. 取得响应后立刻安排 `defer resp.Body.Close()`。这里 `Decode` 在返回前同步消费流，因而函数结束时关闭恰好合适。若未来改成返回一个还没读完的 reader，就必须重新设计关闭责任。

## 4　同一条调用如何走进原版 DSH

原版此处使用 DeepSeek Messages。对照时先看同一段信息在不同协议落到哪里。

| 语义 | 本章 Chat Completions | 原版 DSH 的 Messages 适配器 |
| --- | --- | --- |
| 助手要调用工具 | `tool_calls[].function.arguments` 是字符串 | [`toolInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L17-L38) 把参数解析成对象，放在 `tool_use.input` |
| 结果引用调用 | `role=tool`，带 `tool_call_id` | [`tool_use_id`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L117-L145) 用 `tool_result` 块表达，核查重复、遗漏和孤立的结果 |
| 发送 | 测试地址以 `/chat/completions` 结尾 | [`messagesApiRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L150-L164) 组合路径，带中止信号并请求事件流 |

仓库有两对实现。先从 [Go `DeepSeek.Complete`](../go/harness/deepseek.go) 和 [TS `DeepSeek.complete`](../ts/deepseek.ts) 找出教学协议。要核查和原版更接近的路径，再看 [Go `messagesDeepSeek`](../go/harness/messages.go) 与 [TS `DeepSeekMessages`](../ts/messages.ts)。把一个协议字段拼对，证明不了另一套适配器也对。

## 换一个条件再交卷

把测试的 `Decode` 替身改成每执行一次就给计数器加一。正常请求后应为 1，503 后仍为 1。再把 `model.Complete` 的 `ctx` 换成预先取消的上下文，给服务端加一个请求计数，检查是否收到第三次请求。

本章的成功响应体是空的，测试替身照样能返回 `ok`。下一章将从真实的流里判定什么时候才算收到完整回复。

[失败用例](../go/learn/06_http_test.go) · [Go 参考实现](../go/learn/06_http.go)

---

[05 从工具清单到执行权限](05-policy.md) ← [全书目录](README.md) → [07 从断断续续的字节还原工具调用](07-stream.md)
