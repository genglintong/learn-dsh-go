// Command quote connects the learner's loop to a local wire fixture or an
// explicitly chosen Chat Completions model. No prompts, keys or raw model
// replies are logged.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"dsh-lesson/learn"
)

func main() {
	remote := flag.Bool("live", false, "使用已配置的 Chat Completions 模型")
	flag.Parse()
	quantity, err := strconv.Atoi(flag.Arg(0))
	if err != nil || flag.NArg() != 1 || quantity < 1 || quantity > 100 {
		fmt.Fprintln(os.Stderr, "用法：quote [-live] <1 到 100 的整数>")
		os.Exit(2)
	}
	model := local(quantity)
	if *remote {
		model, err = live()
		if err != nil {
			fmt.Fprintln(os.Stderr, "请检查 DSH_BASE_URL、DSH_MODEL 和 DEEPSEEK_API_KEY")
			os.Exit(2)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err = quote(ctx, model, quantity, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func quote(ctx context.Context, model learn.Model, n int, out io.Writer) error {
	expected := strconv.Itoa(n * 7)
	count := 0
	results := make(map[string]string)
	returned := false
	observe := learn.ModelFunc(func(ctx context.Context, in []learn.Message) (learn.Message, error) {
		count++
		for _, m := range in {
			if m.Role == "tool" && m.Text == "total:"+expected && results[m.ReplyTo] == m.Text {
				returned = true
			}
		}
		fmt.Fprintf(out, "请求 %d · %d 条消息\n", count, len(in))
		return model.Complete(ctx, in)
	})
	run := policy().Guard(func(c learn.Call) string {
		value := learn.Catalog(c)
		if value == "total:"+expected {
			results[c.ID] = value
			fmt.Fprintf(out, "工具 catalog_total · %s\n", value)
		}
		return value
	})
	prompt := fmt.Sprintf("Use catalog_total to compute the price of %d items. After receiving its result, reply with only the total as decimal digits.", n)
	history, err := learn.Loop(ctx, observe, run, nil, prompt, 4)
	if err != nil {
		switch {
		case errors.Is(err, learn.ErrBudget):
			return errors.New("轮次已用完")
		case errors.Is(err, learn.ErrStream):
			return errors.New("未收到完整的流式回答")
		case err.Error() == "provider_http":
			return errors.New("模型服务拒绝请求，请检查地址、认证和模型 ID")
		default:
			return errors.New("模型调用失败，请检查网络和调用格式")
		}
	}
	if !returned || count < 2 || len(history) == 0 || strings.TrimSpace(history[len(history)-1].Text) != expected {
		return errors.New("没有同时验证工具结果与最终数值")
	}
	fmt.Fprintf(out, "PASS · %d × 7 = %s\n", n, expected)
	return nil
}

func policy() learn.Policy { return learn.Permit("catalog_total") }

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

// A real HTTP client and JSON encoder, with an in-memory transport in place
// of a socket. The second response is derived from the observed tool result.
func local(n int) learn.Model {
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		var packet struct {
			Messages []struct {
				Role, Content string
				CallID        string `json:"tool_call_id"`
			}
		}
		if json.NewDecoder(req.Body).Decode(&packet) != nil {
			return nil, learn.ErrStream
		}
		var delta any
		switch msgs := packet.Messages; {
		case len(msgs) == 1:
			fn := map[string]string{"name": "catalog_total", "arguments": fmt.Sprintf(`{"quantity":%d}`, n)}
			delta = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "price", "type": "function", "function": fn}}}
		case len(msgs) == 3 && msgs[2].Role == "tool" && msgs[2].CallID == "price":
			delta = map[string]string{"content": strings.TrimPrefix(msgs[2].Content, "total:")}
		default:
			return nil, learn.ErrStream
		}
		body, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": delta}}})
		if err != nil {
			return nil, err
		}
		stream := "data: " + string(body) + "\n\ndata: [DONE]\n\n"
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(stream))}, nil
	})}
	return learn.HTTPModel{Client: client, URL: "https://example.invalid/chat/completions", Policy: policy(), Decode: learn.DecodeSSE}
}

func live() (learn.Model, error) {
	base, id, key := os.Getenv("DSH_BASE_URL"), os.Getenv("DSH_MODEL"), os.Getenv("DEEPSEEK_API_KEY")
	parsed, err := url.Parse(base)
	bad := errors.New("invalid_config")
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(base, "#") ||
		strings.TrimSpace(id) == "" || strings.TrimSpace(key) == "" {
		return nil, bad
	}
	host := parsed.Hostname()
	loopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && loopback) {
		return nil, bad
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: transport(func(req *http.Request) (*http.Response, error) {
			safely := req.Clone(req.Context())
			safely.Header.Set("Authorization", "Bearer "+key)
			return http.DefaultTransport.RoundTrip(safely)
		})}
	return learn.HTTPModel{Client: client, ModelID: id, URL: strings.TrimRight(base, "/") + "/chat/completions", Policy: policy(), Decode: learn.DecodeSSE}, nil
}
