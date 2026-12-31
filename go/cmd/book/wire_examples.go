package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"dsh-lesson/learn"
)

type captureRequest func(*http.Request) (*http.Response, error)

func (fn captureRequest) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

// Exercise actual request construction. The transport is in memory: this
// reader never opens a model connection or reads a key from the environment.
func (d *example) http(ctx context.Context) error {
	d.Input = "第二次 HTTP 请求"
	d.Detail = "运行 Go 请求编码器。传输层在内存中截获请求，不连接网络。"
	client := &http.Client{Transport: captureRequest(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		var wire struct {
			Stream   bool
			Messages []struct {
				Role  string
				Calls []struct {
					Function struct{ Arguments string }
				} `json:"tool_calls"`
				ID string `json:"tool_call_id"`
			}
		}
		if json.NewDecoder(req.Body).Decode(&wire) != nil || len(wire.Messages) != 4 || len(wire.Messages[1].Calls) != 2 {
			return nil, errors.New("unexpected wire request")
		}
		d.add("Request", "核对请求头", "messagesApiRoot", "req.Header.Set", "本机拦截准备发出的请求，检查方法和类型。地址是占位符，实际不会建立连接。", req.Method+" · "+req.Header.Get("Content-Type"))
		d.add("messages", "计数和流选项", "tool_use_id", "payload :=", "四条消息的角色和顺序不能在转换时被打散。此时最终答案还不存在。", fmt.Sprintf("%d 条 · stream = %t", len(wire.Messages), wire.Stream))
		args := wire.Messages[1].Calls[1].Function.Arguments
		raw, _ := json.Marshal(args)
		d.add("arguments", "检查两层 JSON", "toolInput", "string(call.Args)", "参数在外层载荷里是字符串。原版 Messages 用结构化的 input，两边需要在不同位置解析。", string(raw))
		d.add("tool_call_id", "核对结果指向谁", "tool_use_id", "ReplyTo: m.ReplyTo", "最后的工具结果对应总价调用 b。结果消息携带调用 ID，不能靠工具名称猜测。", "tool_call_id = "+wire.Messages[3].ID)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: req}, nil
	})}
	model := learn.HTTPModel{Client: client, URL: "https://example.invalid/chat/completions", Policy: learn.Permit("catalog_status", "catalog_total"),
		Decode: func(io.Reader) (learn.Message, error) { return learn.Message{Role: "assistant"}, nil }}
	calls := []learn.Call{{ID: "a", Name: "catalog_status", Args: json.RawMessage(`{}`)}, {ID: "b", Name: "catalog_total", Args: json.RawMessage(`{"quantity":3}`)}}
	in := []learn.Message{{Role: "user", Text: "report 3"}, {Role: "assistant", Calls: calls}}
	for _, c := range calls {
		in = append(in, learn.Message{Role: "tool", ReplyTo: c.ID, Text: learn.Catalog(c)})
	}
	_, err := model.Complete(ctx, in)
	return err
}

func (d *example) stream() error {
	d.Input = "index 1 · 0 · 1"
	d.Detail = "对三段固定输入运行 Go 的 DecodeSSE，最后再加终止帧。"
	frame := func(s string) string { return "data: " + s + "\n\n" }
	first := frame(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"b","function":{"name":"catalog_","arguments":"{\"quantity\":"}}]}}]}`)
	second := frame(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"catalog_status","arguments":"{}"}}]}}]}`)
	third := frame(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"function":{"name":"total","arguments":"3}"}}]}}]}`)
	d.add("index = 1", "收到半个名字", "parseSse", "c.Name +=", "第一个出现的调用属于位置 1。片段里只有名称的前半段，不能立刻执行。", "b · catalog_")
	d.add("index = 0", "另一个槽位到达", "deltaChunk", "calls[i] = c", "第二个片段属于位置 0，它的调用 ID 是 a。先写进自己的槽。", "a · catalog_status")
	text := first + second + third
	if _, err := learn.DecodeSSE(strings.NewReader(text)); !errors.Is(err, learn.ErrStream) {
		return errors.New("truncated stream accepted")
	}
	d.add("EOF", "拼完后故意断流", "message_stop", "for scan.Scan()", "名称和参数看起来已经拼完，试着不给终止帧。解析器没有交出任何工具。", learn.ErrStream.Error())
	reply, err := learn.DecodeSSE(strings.NewReader(text + frame("[DONE]")))
	if err != nil || len(reply.Calls) != 2 {
		return errors.New("missing fragments")
	}
	d.add("[DONE]", "加回终止帧", "message_stop", "frame == \"[DONE]\"", "重新运行完整输入，检查按槽位排序后的第二个名称和参数。", reply.Calls[1].Name+" "+string(reply.Calls[1].Args))
	d.add("tool_calls", "按位置交付", "deltaChunk", "slices.Sort(order)", "最终顺序由槽位确定。原版 Messages 也维护内容块的位置，但使用另一套帧。", reply.Calls[0].ID+" → "+reply.Calls[1].ID)
	return nil
}

func (d *example) rpc() error {
	d.Input = "3 帧 · 2 个请求"
	d.Detail = "Go 客户端读取固定的 JSON-RPC 帧。正文另有跨进程命令。"
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","method":"run/event","params":{"seq":1}}`,
		`{"jsonrpc":"2.0","id":1,"result":"ok"}`,
		`{"jsonrpc":"2.0","id":2,"result":null}`,
	}, "\n") + "\n"
	var out strings.Builder
	c := learn.Connect(strings.NewReader(input), &out)
	c.Notify = func(name string, _ json.RawMessage) {
		d.add("notify", "先收到通知", "handleLine", "c.Notify(frame.Method", "首帧只有 method，没有请求 ID。把它交给通知回调，原调用继续等待。", name)
	}
	d.add("Call", "发送第一笔", "request", "c.out.Encode", "一次只允许一笔未完成请求。第一条可读的帧一定会给出它的结果吗？", "id = 1")
	value, err := c.Call("run", map[string]string{"prompt": "hello"})
	if err != nil {
		return err
	}
	d.add("result", "用 ID 匹配", "handleIncomingResponse", "bytes.Equal(frame.ID", "只有数字 ID 等于 1 的这一行才结束第一次等待。", string(value))
	value, err = c.Call("shutdown", struct{}{})
	if err != nil {
		return err
	}
	d.add("shutdown", "保留空结果", "drainLines", "frame.Result == nil", "最后一条回复中有 result，值恰好为 null。这与整个字段缺失不同。", string(value))
	return nil
}
func (d *example) sdk() error {
	d.Input = "通知先到 · 收据后到"
	d.Detail = "真实 Go 客户端读取预设的乱序帧。启动 SDK 子进程请运行第 16 章测试。"
	lines := []string{
		`{"jsonrpc":"2.0","id":1,"result":{}}`,
		`{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"demo","event":{"type":"user/message","data":{"id":"m","source":{"kind":"user"}}}}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"messageId":"m"}}`,
		`{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"demo","event":{"type":"user/message","data":{"id":"extra","source":{"kind":"runtime-context"}}}}}`,
		`{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"demo","event":{"type":"turn/end","data":{"reason":{"kind":"completed"}}}}}`,
		`{"jsonrpc":"2.0","id":3,"result":{}}`,
		`{"jsonrpc":"2.0","id":4,"result":{}}`,
	}
	p, err := learn.Drive(learn.Connect(strings.NewReader(strings.Join(lines, "\n")+"\n"), io.Discard), "/demo")
	if err != nil || len(p.Events) != 3 {
		return errors.New("missing sdk notice")
	}
	d.add("initialize", "先完成握手", "initialize", "client.Call(\"initialize\"", "固定的模拟对端先确认初始化。下一次发送后，我们故意让通知抢先。", "id = 1")
	d.add(p.Events[0], "缓存用户通知", "followup", "userID = event.Data.ID", "属于 demo、来源为 user，先记住它的 ID。此刻还没有收据。", "user · m")
	d.add("receipt", "收据稍后到达", "followup", "receipt.MessageID == \"\"", "收据证明输入被接收。还要匹配通知并等待回合结束。", fmt.Sprintf("accepted = %t", p.Accepted))
	d.add(p.Events[1], "忽略上下文更新", "runtime-context", "Source.Kind == \"user\"", "虽然仍叫 user/message，但来源是运行时，不允许覆盖之前记录的 m。", "runtime-context · extra")
	d.add(p.Events[2], "检查结束原因", "whenIdle", "proof.Completed =", "等待返回后回看事件。这一轮是否以 completed 结尾？", fmt.Sprintf("completed = %t", p.Completed))
	d.add("TurnProof", "综合验收", "performShutdown", "proof.Matched =", "依次检查收据、来源与 ID、正常结束。然后才允许关闭。", fmt.Sprintf("%t · %t · %t", p.Accepted, p.Matched, p.Completed))
	return nil
}
