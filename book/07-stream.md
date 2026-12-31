# 07 从断断续续的字节还原工具调用

假设服务端发来两小段字符串，第一段是 `{"quantity":`，第二段是 `3}`。第一段不能执行。两段拼完能解析 JSON 了，能立即执行吗？先别急，可能还有另一个工具请求正在路上，整条回复也可能在结束信号之前断掉。

## 1　把三个边界分开

```sh
go run ./cmd/learn 07
go test -v ./_work -run '^Test07'
```

`_work/07_stream.go` 的起点只寻找 `[DONE]`，找到就交付一条空助手消息。第一次断流测试居然能通过，下一条才报“逐字节读取不应截断汉字”。把测试拆开看，每一层处理的单位都不同。

| 层 | 一次拿到什么 | 何时认为完整 |
| --- | --- | --- |
| 网络 `Read` | 任意长的一段字节，可能只有一个 | 没有业务上的完整性保证 |
| SSE 事件 | 多行以 `data:` 开始的文本 | 空行结束一帧，注释心跳不产生回复 |
| 助手消息 | 多帧文字和工具增量 | 本练习收到有效 choice，随后读到完整的 `[DONE]` 帧 |

在 `07_stream_test.go` 找 `iotest.OneByteReader`。即使一个汉字被分成多次读取，按行扫描也会把字节收完再交给 JSON 解码器。不要把每个网络片段直接转成一段独立的 Unicode 文本。

## 2　第一遍只拼出一帧

这一遍只导入 `"strings"`。把起点换成这个结构。先用纸跟一次 `: ping\n\ndata: {...}\n\n`。

```go
scan := bufio.NewScanner(io.LimitReader(r, 1<<20))
var data []string
for scan.Scan() {
    line := scan.Text()
    if line != "" {
        if value, ok := strings.CutPrefix(line, "data:"); ok {
            data = append(data, strings.TrimPrefix(value, " "))
        }
        continue
    }
    if len(data) == 0 {
        continue
    }
    frame := strings.Join(data, "\n")
    data = nil
    _ = frame // 临时占位，下面用终止判断和 JSON 解码替换它
}
return Message{}, ErrStream
```

`Scanner` 默认按行切分，同时吃掉 LF 前的 CR。冒号后只移走一个可选空格，不能随意改变内容。`data` 收拢同一事件的多行，遇到空行后清掉。循环走到最后只返回错误。此时能编译，`Test07Stream` 仍会停在“逐字节读取不应截断汉字”。`frame` 只是装好了一帧数据，还没有交给调用方。

## 3　第二遍把一帧投到正确的槽

看测试服务端刻意安排的顺序。按到达次序 `append` 会得到 1、0、1 三个调用。按调用 ID 分组也有问题，续片可能根本不重复 ID。

| 片段 | index | ID | 名字增量 | 参数增量 |
| --- | --- | --- | --- | --- |
| 第 1 帧的前半 | 1 | call-2 | `catalog_` | `{"quantity":` |
| 第 1 帧的后半 | 0 | call-1 | `catalog_status` | `{}` |
| 第 2 帧 | 1 | 省略 | `total` | `3}` |

现在加回 `"encoding/json"` 和 `"unicode/utf8"`。在 `for scan.Scan()` 外创建 `calls := map[int]Call{}`、`var order []int`、`var text strings.Builder` 和 `seen := false`。先用下面这个临时分支替换 `_ = frame`，它只交付文字。

```go
if frame == "[DONE]" && seen {
    return Message{Role: "assistant", Text: text.String()}, nil
}
```

接着在这个分支之后、扫描循环内部，解析普通数据帧。每一帧重新声明一次 `event`。如果把它复用到下一帧，缺少的字段就可能沿用旧值。

```go
var event struct {
    Error json.RawMessage
    Choices []struct {
        Index  *int
        Delta  delta
        Finish string `json:"finish_reason"`
    }
}
if !utf8.ValidString(frame) || json.Unmarshal([]byte(frame), &event) != nil ||
    (len(event.Error) != 0 && string(event.Error) != "null") {
    return Message{}, ErrStream
}
```

遍历 `event.Choices`，`choice.Index == nil` 或负数就返回错误，正数跳过，只在 `*choice.Index == 0` 时继续。`choice.Finish` 可以是空串、`stop` 或 `tool_calls`，否则立即返回 `Message{}, ErrStream`。通过检查后设置 `seen = true` 并调用 `text.WriteString(choice.Delta.Content)`。注意两个 index，外面选候选回答，里面选工具。逐个处理 `choice.Delta.Calls` 中的 `part`。

```go
if part.Index == nil || *part.Index < 0 {
    return Message{}, ErrStream
}
i := *part.Index
c, ok := calls[i]
if !ok {
    order = append(order, i)
}
c.ID += part.ID
c.Name += part.Function.Name
c.Args = append(c.Args, part.Function.Arguments...)
calls[i] = c
```

`*int` 能把“缺失”与合法的 0 区分开。`c` 是从 map 取出的值拷贝，忘记最后一行就没保存。`order` 只在第一次见到槽位时追加，不能每个碎片都加一次。

现在运行 `go test -v ./_work -run '^Test07Stream$'`。这次能读出逐字节送来的汉字，却会报 `流式闭环未完成，错误 <nil>`。为什么没有 Go 错误也没完成？在临时分支里，`calls` 已经有两项，交出去的 `Message.Calls` 却是空的。第 4 章的 `Loop` 一看没有工具要执行，就把这一轮当成了最终回答。第二次 HTTP 请求根本没发。

## 4　最后才发布

最后导入 `"slices"`，用下面的代码**替换**刚才只交付文字的分支。两个分支都保留会发生什么？第一个 `return` 会让后面的完整版本永远执行不到。这个判断必须放在解析普通 JSON 之前，因为 `[DONE]` 是结束标记。看到终止帧时对编号排序，得到 `call-1`、`call-2`，再让第 4 章的循环检查身份并执行。

```go
if frame == "[DONE]" && seen {
    reply := Message{Role: "assistant", Text: text.String()}
    slices.Sort(order)
    for _, i := range order {
        reply.Calls = append(reply.Calls, calls[i])
    }
    return reply, nil
}
```

运行 `go test -v ./_work -run '^Test07'`。这回本机服务收到两次请求。它会检查第二份历史的角色关联和结果，最后才给出“合计 21”。试着去掉排序，或把末尾的第二个换行去掉。前者弄错调用顺序，后者连终止帧都没收全。恢复后运行 `go test ./_work`，确认前七章一起通过。

### 为什么收到终点也会失败

保留 `[DONE]`，每次只改它前面的内容。试一次只靠 `json.Unmarshal` 和整数零值的版本，然后运行这一条。

```sh
go test -v ./_work -run '^Test07RejectIncomplete'
```

| 输入看起来怎样 | 为什么旧版本会交付错误答案 | 要守住的位置 |
| --- | --- | --- |
| 文字后有 `finish_reason="length"` | 流关闭得很整齐，回答却因额度耗尽而被截短 | 选择候选后，写进 `text` 之前 |
| 外层没有 `index` | 整数的零值让“未提供”变成“第一个” | 解码成 `*int`，先判空再解引用 |
| 已收到“报价”，下一帧有 `error` | 旧版只看 `choices`，会忽略最后的错误 | 每一帧检查，出错丢弃暂存的整条消息 |
| 中文位置混入单个 `0xff` | Go 的 JSON 解码器可以把坏字节换成替代字符 | 解码前检查合并后的 UTF-8 字节 |

四个用例都要求拿到 `ErrStream`、空文本和零个调用。只靠错误返回值却放出半截工具参数，调用方仍然可能用错。

## 5　对照原版 DSH，哪一层说了算

- [`parseSse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/sse.ts#L13-L27) 组合文本解码和事件解析，注释也可刷新活动信号。我们的简化读取器只认指定的行格式，限制总读取 1 MiB，并保留 Scanner 默认的单行限制。
- [`deltaChunk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L136-L150) 用内容块的位置和打开状态接收增量。原版 Messages 会区分开始、增量、关闭。这里用 Chat Completions 的工具槽和字符串拼接。
- [`message_stop`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L151-L179) 要求块已闭合且有停止原因，缺少终点时报告流关闭。课堂用 `[DONE]`。两个协议的终止标志不能互换。

在 [Go `readAssistant`](../go/harness/deepseek.go) 和 [TS `frames`、`readAssistant`](../ts/deepseek.ts) 找更严格的检查，尤其是异常结束原因和 index 上界。原版风格的块状态机则在 [Go Messages](../go/harness/messages.go) 和 [TS Messages](../ts/messages.ts)。

## 6　用自己写的循环得到一笔报价

在 `go` 目录运行。第 07 章的起点会额外生成 [quote 命令](../go/learn/cmd/quote/main.go)。如果你用 `-solo 07` 开始这一章，把 `_work` 换成 `_solo07`。

```sh
go run ./_work/cmd/quote 3
```

```text
请求 1 · 1 条消息
工具 catalog_total · total:21
请求 2 · 3 条消息
PASS · 3 × 7 = 21
```

这里为什么从 1 变到 3，上面的测试却从 1 变到 4？报价只需要一个工具。第二次发给模型的三行依次是用户、助手提出请求、工具给出结果。最后一条助手文本留在本地，完整历史有四行。默认程序走真的 HTTP 编码和流式解码，`RoundTripper` 在内存中应答。把 `3` 改成 `4`，先看工具行，再看最后一行。

[报价测试](../go/learn/cmd/quote/main_test.go) 还安排了一个会直接猜出 21 的模型。`quote` 分别观察工具执行、下一次请求里带相同 ID 的结果以及最后的数字。少掉任何一项，程序都不能报成功。这样即使提示词写得不够严密，宿主仍能判定任务有没有按要求完成。

**可选真机实验。** 如果已有授权且支持流式工具调用的 Chat Completions 网关，由环境提供 `DSH_BASE_URL`、`DSH_MODEL` 和 `DEEPSEEK_API_KEY`。地址填写 API 前缀，程序追加 `/chat/completions`。只支持 HTTPS 或本机回环 HTTP，不跟随重定向。确认调用会计入模型用量后再运行下面这条。不要把密钥写入练习文件。

```sh
go run ./_work/cmd/quote -live 4
```

本次用 Magpie 的 Kimi K3.1 Pro 实跑时，两次请求的消息数为 1 和 3，校验结果是 `4 × 7 = 28`。真实模型可能多发一次请求、附加解释或拒绝调用，程序设了四轮上限，只接受约定的数字答案。先用默认示例排查你写的循环，再检查网关。原版 DSH 的 Messages 适配器有另一套停止事件，不能凭这次报价宣称两者的流协议相同。

## 进阶实作　把课堂解析器接到真实 provider 的边界

你已经能拦住被截短的输出。现在把这项约束带入运行时，同时处理更大的一行、错误的工具类型和工具下标上限。先在 `harness` 包复现同样的断言，再改这里的实现。

```sh
go run ./cmd/learn -deep 07
go test -overlay=./_deep07/overlay.json -v ./harness -run '^TestDeep07'
```

编辑 `_deep07/deepseek.go` 的 `readAssistant`。[本关测试](../go/harness/deep07_test.go) · [运行时原文件](../go/harness/deepseek.go)

测试把字节按一次一个交给你。先运行默认起点，它遇到终点就交空白答复。把失败分成三组解决。

1. **字节到帧。** 在 `io.LimitReader(body, 8<<20)` 外包一层 `bufio.Scanner`，单行上限 `1<<20`。先检验 `utf8.ValidString`，用 `strings.Cut` 取 `data` 行，空行触发一次合并。多行用换行连接。把 `sort`、`unicode/utf8` 加回导入区。行被截断或流被截短时不能发布暂存区。
2. **帧到槽位。** 用现成的 `completionFrame`。先检查顶层错误。只收 `index` 明确为 0 的 choice，接收空结束原因、`stop`、`tool_calls`。工具的 index 必须存在，范围 0–127。取出同位置的旧值，累加 ID、名称和参数，写回 map。工具类型一旦出现必须是 `function`。
3. **槽位到消息。** 看到合法 choice 后再看到独立终止帧，才按索引排序。其它结束路径统一交还空消息和 `Code("provider_stream")`。先注释掉长度检查，再跑 `-run '^TestDeep07/输出被截断'`，看看是哪项断言替你防住了半个更新。

原版 [`stopReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L96-L104) 保留 `max_tokens` 的具体原因，由上层继续判断。这里的 Chat Completions 适配器选择拒绝不完整结果。尝试写出两条会触发拒绝、却能保证文本本身是合法 UTF-8 的输入。这个问题迫使我们把编码有效、JSON 有效、模型语义完整分开。

**反向练习**　[故意调换两个片段，看看哪条断言会失败](prove.md#07收到文字收到终止帧和回答完整是三件事)。运行 `go run ./cmd/learn -prove 07`，用自己的测试区分三处故障。

## 第一阶段验收

合上这七章，用白纸重画从 `Loop` 到 `HTTPModel.Complete`、`DecodeSSE`、`Guard` 和 `Catalog` 的顺序。在服务端只改一个条件，让第二个调用的数量越界。你应能预测第二次请求仍有四条消息，最后一条变为 `invalid_arguments`。测试服务器也要改为检查这个新预期。下一章用同样的观察法检查真正的项目实现。

[失败用例](../go/learn/07_stream_test.go) · [Go 参考实现](../go/learn/07_stream.go)

---

[06 把同一段对话装进 HTTP 请求](06-http.md) ← [全书目录](README.md) → [08 换上仓库里的运行时，检查第二次请求](08-trace.md)
