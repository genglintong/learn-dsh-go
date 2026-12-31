package cart

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"dsh-lesson/harness"
)

// The default test never opens a configured provider. The extra flag is
// deliberately separate from the credentials in the caller's environment.
var liveCart = flag.Bool("cart-live", false, "向已授权的 Chat Completions 网关发送本题的合成订单，可能计费")

const instruction = "The user provides a JSON order. In your first response call unit_price exactly once for each sku in one batch of two function calls. Use only sku as the argument. After receiving both unit prices in cents, compute the sum of quantity times unit price. Your final response must be exactly total:<integer cents> with no spaces, explanations or formatting."

func TestGateway(t *testing.T) {
	var base, model, key string
	if *liveCart {
		base, model, key = os.Getenv("DSH_BASE_URL"), os.Getenv("DSH_MODEL"), os.Getenv("DEEPSEEK_API_KEY")
	} else {
		server := httptest.NewServer(http.HandlerFunc(offlineChat))
		t.Cleanup(server.Close)
		base, model, key = server.URL, "cart-fixture", "offline"
	}
	provider, err := harness.NewChatCompletions(base, model, key)
	if err != nil {
		t.Fatal("请配置 DSH_BASE_URL、DSH_MODEL 和 DEEPSEEK_API_KEY")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var reads atomic.Int32
	var rounds, paired int
	var ids []string
	probe := modelFunc(func(ctx context.Context, in []harness.Message, defs []harness.ToolDefinition) (harness.Message, error) {
		rounds++
		if rounds > 2 || len(defs) != 1 || defs[0].Function.Name != "unit_price" {
			return harness.Message{}, errors.New("unexpected request")
		}
		// Log counts only. The model chooses its own IDs, and may request
		// the two SKUs in either order.
		if rounds == 2 {
			if len(in) != 4 || len(ids) != 2 {
				return harness.Message{}, errors.New("missing pair")
			}
			for i, id := range ids {
				m := in[2+i]
				if m.Role != "tool" || id == "" || m.ToolCallID != id || m.IsError {
					return harness.Message{}, errors.New("bad pair")
				}
				paired++
			}
		}
		messages := append([]harness.Message{{Role: "system", Content: instruction}}, in...)
		out, err := provider.Complete(ctx, messages, defs)
		for _, call := range out.ToolCalls {
			ids = append(ids, call.ID)
		}
		return out, err
	})
	n, err := Quote(ctx, probe, order(), func(ctx context.Context, sku string) (int, error) {
		reads.Add(1)
		return catalog(ctx, sku)
	})
	t.Logf("外部网关 %t · 模型请求 %d · 工具请求 %d · 查价 %d · 配对 %d", *liveCart, rounds, len(ids), reads.Load(), paired)
	switch err {
	case nil:
	case harness.Code("provider_http"):
		t.Fatal("网关拒绝请求，检查模型与接入配置")
	case harness.Code("provider_transport"):
		t.Fatal("连接或超时错误")
	case harness.Code("provider_stream"):
		t.Fatal("网关未返回完整的流式回答")
	default:
		t.Fatal("没有通过独立验收，请先跑六组业务测试，再核对模型是否一次请求了两项工具并按约定返回金额")
	}
	if rounds != 2 || len(ids) != 2 || reads.Load() != 2 || paired != 2 || n != 61 {
		t.Fatal("报价未通过。请核对请求、读取、回填和最终金额")
	}
	t.Log("验收通过 · 61 分")
}

// The local stand-in sees the actual JSON request. It checks the two
// returned prices against the call IDs it issued before proposing a total.
func offlineChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []harness.Message        `json:"messages"`
		Tools    []harness.ToolDefinition `json:"tools"`
		Stream   bool                     `json:"stream"`
		Thinking json.RawMessage          `json:"thinking"`
	}
	if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil ||
		!req.Stream || req.Thinking != nil || len(req.Tools) != 1 || req.Tools[0].Function.Name != "unit_price" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m := req.Messages
	if len(m) < 2 || m[0].Role != "system" || m[0].Content != instruction || m[1].Role != "user" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	switch {
	case len(m) == 2:
		// Send index 1 first. The order in the reconstructed call list
		// must still be book, pen.
		for _, c := range []struct {
			index   int
			id, sku string
		}{{1, "p", "pen"}, {0, "b", "book"}} {
			call := lookup(c.id, c.sku)
			b, _ := json.Marshal(call.Function)
			fmt.Fprintf(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":%d,"id":%q,"type":"function","function":%s}]}}]}`+"\n\n", c.index, c.id, b)
		}
	case len(m) == 5 && m[2].Role == "assistant" && len(m[2].ToolCalls) == 2 &&
		m[3].Role == "tool" && m[3].ToolCallID == "b" && m[3].Content == "20" &&
		m[4].Role == "tool" && m[4].ToolCallID == "p" && m[4].Content == "7":
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"total:61"},"finish_reason":"stop"}]}`+"\n\n")
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}
