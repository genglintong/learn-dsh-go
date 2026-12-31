# 15 同一条管道里，哪一行才是回复

假设你要写一个编辑器插件。插件把任务交给另一个进程，Agent 想在结束前告诉你“开始查目录了”。如果你发送一行后只读一行，屏幕上可能会显示“已完成”，实际上连模型都还没开始调用。

## 1　先观察真实进程，再缩小问题

在 `go` 目录执行。下面的 JSON 是合成输入，`events:true` 表示要求进度。

```sh
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"run","params":{"prompt":"hello","events":true}}' '{"jsonrpc":"2.0","id":2,"method":"shutdown","params":{}}' | go run ./cmd/dsh rpc
```

找到最早一个顶层带 `id` 的对象。前面几行是 `run/event`，它们在 `params` 内有 `requestId`，顶层没有响应 ID。完成一条命令并不保证只会收到一行。

```sh
go run ./cmd/learn 15
go test -v ./_work -run '^Test15([^0-9]|$)'
```

`_work/15_rpc.go` 里的起点恰好只读一行。测试把真实传输缩成三行，先一条通知，再给 `id=1` 一个 `"ok"`，最后给 `id=2` 一个 `null`。顺序固定，便于在调试器里单步跟进。

## 2　先让请求能被认领

`Connect` 把输入变成跨请求共用的 `bufio.Scanner`，把输出变成 `json.Encoder`。读写器被接口隔离，所以测试可以用字符串和内存缓冲区，下一章再接进程管道。不要每次 `Call` 都新建 Scanner，前一个可能预读了后几行。

保留起点里 `c.seq++` 和 `c.out.Encode(...)`。每次编码写一份完整 JSON 并带换行。先只加回 `"errors"`。想象一下自己是对端。你会给每一行都分配编号，还是只给需要回复的行分配编号？

## 3　把读取一次改为读到自己的回复

先写循环和通知分支，把起点里单次 `Scan` 的逻辑移走。`RawMessage` 让我们暂时只拆开信封，把载荷交给知道业务结构的人。

```go
for c.in.Scan() {
    var frame struct {
        JSONRPC string
        ID, Result, Error, Params json.RawMessage
        Method string
    }
    if json.Unmarshal(c.in.Bytes(), &frame) != nil || frame.JSONRPC != "2.0" {
        return nil, errors.New("bad frame")
    }
    if frame.Method != "" && frame.ID == nil {
        if c.Notify != nil {
            c.Notify(frame.Method, frame.Params)
        }
        continue
    }
    return frame.Result, nil // 临时写法，还没有检查响应
}
if err := c.in.Err(); err != nil {
    return nil, err
}
return nil, io.ErrUnexpectedEOF
```

重跑 `go test -v ./_work -run '^Test15([^0-9]|$)'`。现在前两次调用通过，第三次会报 `不能接受错误的 ID、错误响应或断流`。找到造成这次失败的第一个样本。明明两边都写着 1，为什么要拒绝？

现在再导入 `"bytes"`，在 `c.seq++` 后用 `id, _ := json.Marshal(c.seq)` 保存本次整数 ID 的 JSON 表示。这里被编码的类型总是 `int`。用下面的判断**替换**临时的 `return frame.Result, nil`。响应不能再携带方法名，ID 必须和请求匹配。出现 error 就按本地规则报告失败，不能带出未知的远端正文。最后确认 result **存在**。

```go
if frame.Method != "" || !bytes.Equal(frame.ID, id) {
    return nil, errors.New("unexpected response id")
}
if frame.Error != nil {
    return nil, errors.New("rpc error: " + method)
}
if frame.Result == nil {
    return nil, errors.New("missing result")
}
return frame.Result, nil
```

## 4　用类型区分四个看起来相似的值

| 收到的 JSON | `RawMessage` 中是什么 | 本客户端的判断 |
| --- | --- | --- |
| 没有 `result` | nil | 不能确认为成功 |
| `"result":null` | 四个字节 `null` | 合法结果 |
| `"id":1` | 单字节 `1` | 可匹配本次请求 |
| `"id":"1"` | 带双引号的三个字节 | 拒绝匹配整数 1 |

运行 `go test -v ./_work -run '^Test15([^0-9]|$)'`。把测试里的第一个通知复制两次，应该仍能读到结果。删掉结果行则不得返回成功。在这里我们只接受自己发出的十进制整数编码，并且一次只等待一份回复。不能让两个 goroutine 在同一 Scanner 上调用 `Call`，通知回调里也不要重入它。

## 5　对照原版 DSH 的传输层

- [`request`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L126-L154) 生成字符串 ID，并为在途请求保存等待者。练习只需要一个整数和一个同步等待点。
- [`drainLines`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L186-L206) 拆行，[`handleLine`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L207-L229) 区分请求、响应和通知。原版可以双向请求。我们遇到带 method 和 id 的服务端请求会拒绝，审批等反向调用另需处理。
- [`handleIncomingResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L246-L260) 根据 ID 查找并移除等待者。原版会忽略找不到等待者的响应，单请求练习则明确报错，避免把未知响应给错调用方。

本章命令使用 [Go `dispatchRPC`](../go/cmd/dsh/rpc.go) 和 [TS `dispatch`](../ts/rpc.ts) 所定义的课程方法。[对照程序](../tests/upstream-rpc.mjs) 用原版行传输与两端核查解析错误、通知和有 ID 的回复。`run`、`run/event` 属于课程。下一章换到原版 SDK 风格的 `session/prompt` 与 `session.event`，仍然复用刚写好的读写器。

[失败用例](../go/learn/15_rpc_test.go) · [Go 参考实现](../go/learn/15_rpc.go)

---

[14 安全修改一行 Go 代码](14-edit.md) ← [全书目录](README.md) → [16 收到了消息，什么时候才算完成](16-sdk.md)
