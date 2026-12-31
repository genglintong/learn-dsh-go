package learn

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func Test06HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/busy" {
			http.Error(w, "demo error body", 503)
			return
		}
		var body struct {
			Messages []wireMessage `json:"messages"`
			Stream   bool
			Tools    []struct{ Function function }
		}
		if r.Method != "POST" || r.URL.Path != "/chat/completions" || r.Header.Get("Content-Type") != "application/json" ||
			json.NewDecoder(r.Body).Decode(&body) != nil || !body.Stream || len(body.Messages) != 3 || len(body.Tools) != 1 || body.Tools[0].Function.Name != "catalog_total" {
			t.Error("检查 HTTP 方法、路径、stream、工具和消息数")
			w.WriteHeader(400)
			return
		}
		ask, result := body.Messages[1], body.Messages[2]
		if ask.Role != "assistant" || result.Role != "tool" || len(ask.Calls) != 1 || ask.Calls[0].ID != "call-2" || ask.Calls[0].Type != "function" ||
			ask.Calls[0].Function.Name != "catalog_total" || ask.Calls[0].Function.Arguments != `{"quantity":3}` || result.ReplyTo != "call-2" {
			t.Error("检查 tool_calls.function.arguments 和结果的 tool_call_id")
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	m := HTTPModel{Client: srv.Client(), URL: srv.URL + "/chat/completions", Policy: Permit("catalog_total"), Decode: func(io.Reader) (Message, error) {
		return Message{Role: "assistant", Text: "ok"}, nil
	}}
	in := []Message{{Role: "user", Text: "total 3"}, {Role: "assistant", Calls: reportCalls()[1:]}, {Role: "tool", Text: "total:21", ReplyTo: "call-2"}}
	if _, err := m.Complete(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	m.URL = srv.URL + "/busy"
	if _, err := m.Complete(t.Context(), in); err == nil || err.Error() != "provider_http" {
		t.Fatal("HTTP 错误不能进入流解码器或透传响应正文")
	}
	t.Log("POST /chat/completions → 第三个消息用 call-2 指回第二个消息")
}
