package cart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"dsh-lesson/harness"
)

type modelFunc func(context.Context, []harness.Message, []harness.ToolDefinition) (harness.Message, error)

func (f modelFunc) Complete(ctx context.Context, in []harness.Message, defs []harness.ToolDefinition) (harness.Message, error) {
	return f(ctx, in, defs)
}

func order() []Line { return []Line{{"pen", 3}, {"book", 2}} }

func lookup(id, sku string) harness.ToolCall {
	return harness.ToolCall{ID: id, Type: "function", Function: harness.ToolFunction{
		Name: "unit_price", Arguments: fmt.Sprintf(`{"sku":%q}`, sku),
	}}
}

func request(calls ...harness.ToolCall) harness.Message {
	return harness.Message{Role: "assistant", ToolCalls: calls}
}

func answer(text string) harness.Message { return harness.Message{Role: "assistant", Content: text} }

func scripted(final string, calls ...harness.ToolCall) harness.Model {
	return modelFunc(func(_ context.Context, in []harness.Message, _ []harness.ToolDefinition) (harness.Message, error) {
		if len(in) == 1 && len(calls) > 0 {
			return request(calls...), nil
		}
		return answer(final), nil
	})
}

func catalog(_ context.Context, sku string) (int, error) {
	return map[string]int{"pen": 7, "book": 20}[sku], nil
}

// Start here. First check the boundary without relying on any goroutine order.
func TestCartWire(t *testing.T) {
	var rounds int
	model := modelFunc(func(_ context.Context, in []harness.Message, defs []harness.ToolDefinition) (harness.Message, error) {
		rounds++
		if len(defs) != 1 || defs[0].Type != "function" || defs[0].Function.Name != "unit_price" {
			t.Fatal("只公布 unit_price，不要带上默认目录工具")
		}
		var shape struct {
			Type                 string
			Required             []string
			Properties           map[string]struct{ Type string }
			AdditionalProperties *bool
		}
		raw, err := json.Marshal(defs[0].Function.Parameters)
		if err != nil || json.Unmarshal(raw, &shape) != nil || shape.Type != "object" ||
			!slices.Equal(shape.Required, []string{"sku"}) || len(shape.Properties) != 1 ||
			shape.Properties["sku"].Type != "string" || shape.AdditionalProperties == nil || *shape.AdditionalProperties {
			t.Fatal("unit_price 的 JSON Schema 应只允许一个必填字符串 sku")
		}
		var got []Line
		if len(in) == 0 || in[0].Role != "user" || json.Unmarshal([]byte(in[0].Content), &got) != nil || !slices.Equal(got, order()) {
			t.Fatal("首条消息应是原始订单 JSON")
		}
		if rounds == 1 {
			if len(in) != 1 {
				t.Fatal("本次报价不继承其他订单")
			}
			// Intentionally reverse the user's order. Match by ID, not row number.
			return request(lookup("b", "book"), lookup("p", "pen")), nil
		}
		if len(in) != 4 || in[1].Role != "assistant" || len(in[1].ToolCalls) != 2 {
			t.Fatal("第二次请求应保留助手的两项调用和两条结果")
		}
		for i, want := range []struct{ id, text string }{{"b", "20"}, {"p", "7"}} {
			m := in[i+2]
			if m.Role != "tool" || m.IsError || m.ToolCallID != want.id || m.Content != want.text {
				t.Errorf("第 %d 项要按调用顺序带回 ID %s 和单价 %s", i+1, want.id, want.text)
			}
		}
		return answer("total:61"), nil
	})
	lines := order()
	n, err := Quote(t.Context(), model, lines, catalog)
	if n != 61 || err != nil || rounds != 2 || !slices.Equal(lines, order()) {
		t.Fatalf("3×7 + 2×20 = 61，预期两次模型调用。得到 %d，调用 %d 次，错误 %v", n, rounds, err)
	}
}

func TestCartInput(t *testing.T) {
	var calls atomic.Int32
	m := modelFunc(func(context.Context, []harness.Message, []harness.ToolDefinition) (harness.Message, error) {
		calls.Add(1)
		return answer("total:61"), nil
	})
	fetch := func(context.Context, string) (int, error) { calls.Add(1); return 7, nil }
	for _, bad := range [][]Line{
		nil, {{"pen", 1}}, {{"pen", 1}, {"book", 2}, {"box", 3}}, {{"pen", 1}, {"pen", 2}},
		{{"  ", 1}, {"book", 1}}, {{"pen", 0}, {"book", 2}}, {{"pen", 1}, {"book", 101}},
	} {
		if n, err := Quote(t.Context(), m, bad, fetch); n != 0 || !errors.Is(err, ErrCart) || calls.Load() != 0 {
			t.Fatalf("无效订单应当在任何调用前得到 ErrCart，返回 %d，错误 %v，调用 %d 次", n, err, calls.Load())
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if n, err := Quote(ctx, m, order(), fetch); n != 0 || !errors.Is(err, context.Canceled) || calls.Load() != 0 {
		t.Fatal("已取消的报价不能调用模型或读取价格")
	}
}

func TestCartOverlap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		both := make(chan struct{})
		var started atomic.Int32
		fetch := func(ctx context.Context, sku string) (int, error) {
			if started.Add(1) == 2 {
				close(both)
			}
			select {
			case <-both:
				return map[string]int{"tea": 11, "fig": 3}[sku], nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}
		m := scripted("total:50", lookup("X", "tea"), lookup("Y", "fig"))
		n, err := Quote(ctx, m, []Line{{"tea", 4}, {"fig", 2}}, fetch)
		if err != nil || n != 50 || started.Load() != 2 || ctx.Err() != nil {
			t.Fatalf("两次读取都要进入 fetch 才能返回，检查并发声明以及持锁范围。得到 %d，错误 %v", n, err)
		}
	})
}

func TestCartTrust(t *testing.T) {
	p, b := lookup("p", "pen"), lookup("b", "book")
	if n, err := Quote(t.Context(), scripted("total:61", p, b), order(), catalog); err != nil || n != 61 {
		t.Error("先确认合规的报价能通过，全部拒绝也会漏掉错误")
	}

	extra := lookup("a", "pen")
	extra.Function.Arguments = `{"sku":"pen","quantity":1}`
	other := lookup("x", "book")
	other.Function.Name = "catalog_total"
	for _, tc := range []struct {
		name   string
		end    string
		calls  []harness.ToolCall
		forbid string
	}{
		{"猜中也拒绝", "total:61", nil, ""},
		{"少查一种", "total:61", []harness.ToolCall{p}, ""},
		{"重查同一种", "total:61", []harness.ToolCall{p, lookup("q", "pen"), b}, ""},
		{"调用编号冲突", "total:61", []harness.ToolCall{p, lookup("p", "book")}, "*"},
		{"请求单外价格", "total:61", []harness.ToolCall{p, b, lookup("c", "private")}, "private"},
		{"夹带数量", "total:61", []harness.ToolCall{extra, b}, "pen"},
		{"夹带未知工具", "total:61", []harness.ToolCall{p, b, other}, ""},
		{"虚报总价", "total:60", []harness.ToolCall{p, b}, ""},
		{"混入其他文字", "total:61 paid", []harness.ToolCall{p, b}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			reads := map[string]int{}
			fetch := func(ctx context.Context, sku string) (int, error) {
				mu.Lock()
				reads[sku]++
				mu.Unlock()
				return catalog(ctx, sku)
			}
			n, err := Quote(t.Context(), scripted(tc.end, tc.calls...), order(), fetch)
			if n != 0 || err == nil {
				t.Fatal("不能接受缺失、出错或与工具证据不符的报价")
			}
			mu.Lock()
			defer mu.Unlock()
			for sku, k := range reads {
				if k > 1 || sku == tc.forbid || tc.forbid == "*" {
					t.Fatal("发现重复、越权或非法批次中的实际读取")
				}
			}
		})
	}
}

func TestCartFailure(t *testing.T) {
	for _, price := range []int{-1, 0, 1000001, 7} {
		var rounds int
		m := modelFunc(func(_ context.Context, in []harness.Message, _ []harness.ToolDefinition) (harness.Message, error) {
			rounds++
			if rounds == 1 {
				return request(lookup("p", "pen"), lookup("b", "book")), nil
			}
			if len(in) != 4 || in[2].ToolCallID != "p" || !in[2].IsError || in[2].Content != "price_unavailable" {
				t.Fatal("查价错误应按 ID 回填统一错误，不能把内部错误交给模型")
			}
			return answer("total:61"), nil
		})
		n, err := Quote(t.Context(), m, order(), func(ctx context.Context, sku string) (int, error) {
			if sku == "book" {
				return catalog(ctx, sku)
			}
			if price == 7 {
				return price, errors.New("exercise lookup error")
			}
			return price, nil
		})
		if n != 0 || !errors.Is(err, ErrUnverified) || rounds != 2 {
			t.Fatalf("失败后仍要回填，再由宿主拒绝报价。错误 %v，调用 %d 次", err, rounds)
		}
	}
}

func TestCartIsolation(t *testing.T) {
	// Coincident callers may reuse both SKUs and model-chosen call IDs.
	var finished sync.WaitGroup
	for i := 1; i <= 12; i++ {
		finished.Go(func() {
			lines := []Line{{"pen", 1}, {"book", 100}}
			expected := 100000000 + i
			m := scripted(fmt.Sprintf("total:%d", expected), lookup("a", "pen"), lookup("b", "book"))
			n, err := Quote(t.Context(), m, lines, func(_ context.Context, sku string) (int, error) {
				if sku == "book" {
					return 1000000, nil
				}
				return i, nil
			})
			if n != expected || err != nil {
				t.Errorf("并发订单不应共享查价记录，期望 %d，得到 %d，错误 %v", expected, n, err)
			}
		})
	}
	finished.Wait()
}
