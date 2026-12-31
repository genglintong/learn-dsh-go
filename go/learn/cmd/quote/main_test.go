package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dsh-lesson/learn"
)

func TestQuoteEvidence(t *testing.T) {
	for _, n := range []int{1, 3, 100} {
		var log bytes.Buffer
		if err := quote(t.Context(), local(n), n, &log); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(log.String(), fmt.Sprintf("PASS · %d × 7 = %d", n, n*7)) || !strings.Contains(log.String(), "请求 2 · 3 条消息") {
			t.Fatal("需要一次有回填的模型调用和独立验收")
		}
	}
	fake := learn.ModelFunc(func(context.Context, []learn.Message) (learn.Message, error) {
		return learn.Message{Role: "assistant", Text: "21"}, nil
	})
	if err := quote(t.Context(), fake, 3, &bytes.Buffer{}); err == nil {
		t.Fatal("猜中数值不能取代工具证据")
	}
}

func TestQuoteGateway(t *testing.T) {
	t.Setenv("DSH_MODEL", "fixture")
	t.Setenv("DEEPSEEK_API_KEY", "synthetic-test")
	for _, base := range []string{"", "http://example.invalid", "https://example.invalid?a=b", "https://example.invalid#frag", "https://input@example.invalid"} {
		t.Setenv("DSH_BASE_URL", base)
		if _, err := live(); err == nil {
			t.Fatal("拒绝不明确的请求地址")
		}
	}
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusBadRequest} {
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-test" {
				t.Error("请求路径或认证错误")
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(status)
			fmt.Fprint(w, "body-must-stay-private")
		}))
		t.Setenv("DSH_BASE_URL", server.URL+"/v1/")
		model, err := live()
		if err != nil {
			server.Close()
			t.Fatal(err)
		}
		var out bytes.Buffer
		err = quote(t.Context(), model, 3, &out)
		server.Close()
		if calls != 1 || err == nil || strings.Contains(out.String()+err.Error(), "body-must-stay-private") || strings.Contains(out.String(), "synthetic-test") {
			t.Fatal("错误响应不能被转发、跟随或直接打印")
		}
	}
}

func TestQuoteThroughLoopback(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			Stream   bool
			Model    string
			Tools    []struct{ Function struct{ Name string } }
			Messages []struct {
				Role, Content string
				CallID        string `json:"tool_call_id"`
			}
		}
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-test" ||
			json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "fixture" || !req.Stream || len(req.Tools) != 1 ||
			req.Tools[0].Function.Name != "catalog_total" {
			t.Error("检查地址、认证、工具和模型选择")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch {
		case calls == 1 && len(req.Messages) == 1:
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"tool_calls","delta":{"tool_calls":[{"index":0,"id":"order","function":{"name":"catalog_total","arguments":"{\"quantity\":4}"}}]}}]}`)
		case calls == 2 && len(req.Messages) == 3 && req.Messages[2].Role == "tool" && req.Messages[2].CallID == "order" && req.Messages[2].Content == "total:28":
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"finish_reason":"stop","delta":{"content":"28"}}]}`)
		default:
			t.Error("检查工具结果和调用 ID 是否成对回填")
		}
		fmt.Fprint(w, "\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	t.Setenv("DSH_BASE_URL", server.URL+"/v1/")
	t.Setenv("DSH_MODEL", "fixture")
	t.Setenv("DEEPSEEK_API_KEY", "synthetic-test")
	model, err := live()
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if err := quote(t.Context(), model, 4, &log); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if calls != 2 || !strings.Contains(log.String(), "PASS · 4 × 7 = 28") || strings.Contains(log.String(), "synthetic-test") {
		t.Fatal("需要经 HTTP 成功回填两轮，输出不能包含认证头")
	}
}
