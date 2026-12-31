package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
)

func Test07Stream(t *testing.T) {
	frame := func(d string) string { return `data: {"choices":[{"index":0,"delta":` + d + "}]}\r\n\r\n" }
	const end = "data: [DONE]\n\n"
	first := frame(`{"tool_calls":[{"index":1,"id":"call-2","function":{"name":"catalog_","arguments":"{\"quantity\":"}},{"index":0,"id":"call-1","function":{"name":"catalog_status","arguments":"{}"}}]}`)
	second := frame(`{"tool_calls":[{"index":1,"function":{"name":"total","arguments":"3}"}}]}`)
	if _, err := DecodeSSE(strings.NewReader(first + second)); !errors.Is(err, ErrStream) {
		t.Fatal("断流不能交付工具请求")
	}
	text := frame(`{"content":"合计 21"}`)
	got, err := DecodeSSE(iotest.OneByteReader(strings.NewReader(": ping\n\n" + text + end)))
	if err != nil || got.Text != "合计 21" {
		t.Fatal("逐字节读取不应截断汉字")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []wireMessage }
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if len(req.Messages) == 1 {
			fmt.Fprint(w, first, second, end)
			return
		}
		if len(req.Messages) != 4 || req.Messages[2].ReplyTo != "call-1" || req.Messages[2].Content != "catalog:ok" ||
			req.Messages[3].ReplyTo != "call-2" || req.Messages[3].Content != "total:21" {
			t.Error("先到达的 index=1 不能抢占 index=0 的位置，参数必须拼完整")
		}
		fmt.Fprint(w, text, end)
	}))
	defer srv.Close()
	m := HTTPModel{Client: srv.Client(), URL: srv.URL + "/chat/completions", Policy: Permit("catalog_status", "catalog_total"), Decode: DecodeSSE}
	out, err := Loop(t.Context(), m, m.Policy.Guard(Catalog), nil, "report 3", 2)
	if err != nil || len(out) != 5 || out[4].Text != "合计 21" {
		t.Fatalf("流式闭环未完成，错误 %v", err)
	}
	t.Log("两次回环 HTTP 请求 → index 1,0,1 → call-1,call-2 → 合计 21")
}

func Test07RejectIncomplete(t *testing.T) {
	const good = `data: {"choices":[{"index":0,"delta":{"content":"报价"}}]}` + "\n\n"
	const end = "data: [DONE]\n\n"
	for _, tc := range []struct{ name, frame string }{
		{"明确截断", strings.Replace(good, `"index":0`, `"index":0,"finish_reason":"length"`, 1)},
		{"没有候选序号", strings.Replace(good, `"index":0,`, "", 1)},
		{"尾部报错", good + `data: {"error":{"message":"fixture"}}` + "\n\n"},
		{"损坏编码", strings.Replace(good, "报价", "\xff", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := DecodeSSE(strings.NewReader(tc.frame + end))
			if !errors.Is(err, ErrStream) || m.Text != "" || len(m.Calls) > 0 {
				t.Fatal("终止帧不能把不完整的模型回答变成成功")
			}
		})
	}
}
