package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"dsh-lesson/harness"
	"dsh-lesson/learn/cart"
)

// This actor deliberately changes just one choice. The production-like
// lookup, dispatch, message pairing and final verification run in Go.
type cartActor struct {
	mode, answer, visible string
	results               []string
}

func (a *cartActor) Complete(_ context.Context, in []harness.Message, defs []harness.ToolDefinition) (harness.Message, error) {
	if len(defs) != 1 || len(in) == 0 {
		return harness.Message{}, errors.New("unexpected cart request")
	}
	a.visible = defs[0].Function.Name
	if len(in) == 1 && a.mode != "guess" {
		call := func(id, sku string) harness.ToolCall {
			return harness.ToolCall{Type: "function", ID: id, Function: harness.ToolFunction{
				Name: "unit_price", Arguments: fmt.Sprintf(`{"sku":%q}`, sku),
			}}
		}
		calls := []harness.ToolCall{call("b", "book"), call("p", "pen")}
		if a.mode == "extra" {
			calls = append(calls, call("x", "lamp"))
		}
		return harness.Message{Role: "assistant", ToolCalls: calls}, nil
	}
	for _, item := range in {
		if item.Role == "tool" {
			a.results = append(a.results, item.ToolCallID+" → "+item.Content)
		}
	}
	a.answer = "total:61"
	if a.mode == "wrong" {
		a.answer = "total:60"
	}
	return harness.Message{Role: "assistant", Content: a.answer}, nil
}

func (d *example) cart(ctx context.Context, mode string) error {
	switch mode {
	case "":
		mode = "ok"
	case "ok", "guess", "extra", "wrong":
	default:
		return errors.New("unknown cart mode")
	}
	lines := []cart.Line{{SKU: "pen", Quantity: 3}, {SKU: "book", Quantity: 2}}
	model := &cartActor{mode: mode}
	var calls atomic.Int32
	prices := map[string]int{"pen": 7, "book": 20}
	total, err := cart.Quote(ctx, model, lines, func(_ context.Context, sku string) (int, error) {
		calls.Add(1)
		return prices[sku], nil
	})
	d.Input = "pen × 3 · book × 2"
	d.Detail = "本机实际运行 Go 报价程序。切换模型行为，检查为什么同一句回答会得到不同的验收结果。"
	d.add("order", "保存数量", "markAgentLoopRequest", "qty[line.SKU] = line.Quantity", "用户给数量，价格服务给单价。先把数量留在宿主里，谁也不能用工具参数偷换订单。", d.Input)
	d.add("schema", "公布唯一工具", "toolStep.declarations", "harness.NewSDKRegistry", "这次只交给模型一个查单价的函数。没有修改数量的入口。", model.visible)

	if mode != "guess" {
		d.add("lookup", "并发查单价", "isConcurrencySafe", "ConcurrencySafe:", "模型先要求查书，再要求查笔。只有订单内首次出现的 SKU 才能进入查价函数。", fmt.Sprintf("实际查价 %d 次", calls.Load()))
		d.Events[len(d.Events)-1].File = "/go/learn/cart/lookup.go"
		if mode == "extra" {
			d.add("scope", "拒绝单外商品", "denialReason", "!l.reserve(sku)", "夹带了第三次请求，想查灯的价格。看调用次数，拒绝发生在真正读取之前。", "x → lamp")
			d.Events[len(d.Events)-1].File = "/go/learn/cart/lookup.go"
		}
		d.add("feedback", "按调用 ID 回填", "createToolResultMessage", "event.Type == \"tool.result\"", "模型看到的结果按请求顺序排列。对照工具事件，错误也得有一条带着原编号的回复。", strings.Join(model.results, " · "))
	}
	d.add("answer", "模型交出总价", "toolCalls.length", "app.RunSDKObserved", "模型已结束本回合。能不能收下这份报价？先看有没有取到每种商品的单价。", model.answer)
	switch {
	case mode == "ok" && err == nil && total == 61:
		d.add("verified", "接受报价", "toolCalls.length", "return total, nil", "独立验算得到 3 × 7 + 2 × 20 = 61。两个价格和最后的回答都符合要求。", "通过 · 61 分")
	case !errors.Is(err, cart.ErrUnverified) || total != 0:
		return errors.New("unexpected cart verdict")
	case mode == "guess":
		d.add("rejected", "拒绝猜中的报价", "toolCalls.length", "completed != len(qty)", "答案碰巧是 61，但没有一次实际查价。只检查最后的文本会漏过这个错误。", "拒绝 · 缺少查价")
	case mode == "extra":
		d.add("rejected", "拒绝额外请求", "denialReason", "event.Code !=", "两项合法单价都查到了。第三条工具记录里还有一次拒绝，整份报价不能通过。", "拒绝 · 越权请求")
	case mode == "wrong":
		d.add("rejected", "拒绝错误总价", "toolCalls.length", "out.Text !=", "单价都正确，模型却回答 60。宿主用自己保存的数量与实际单价重新计算。", "拒绝 · 60 ≠ 61")
	default:
		return errors.New("unexpected quote failure")
	}
	return nil
}
