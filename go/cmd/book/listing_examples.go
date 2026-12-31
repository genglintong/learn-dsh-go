package main

import (
	"fmt"
	"strings"

	"dsh-lesson/learn"
)

var listingScenarios = map[string]launchScenario{
	"listingid": {[]string{"refresh", "same", "lost", "late"}, [3]launchStep{
		{"记录请求发出时的目录", "capture", "captured := source.Active", "看原版怎样一次收集当前根目录和调用者作用域内的可用定义。留意快照的颗粒度。"},
		{"同名条目也会重新创建", "createMcpToolDefinition", "for _, offered := range captured.Names", "沿原始名字找到公开名称。每次成功同步都重新创建工具定义，连接仍可保持不变。"},
		{"核对声明的对象", "declares", "source.Active == captured", "阅读原版按名称找到条目后使用的比较运算符。复用同一条连接能否保证旧定义仍在？"},
	}},
	"loadmemory": {[]string{"drop", "offline", "empty", "returning"}, [3]launchStep{
		{"确定是否真的发布", "eligible", "for _, name := range offered", "同步结果回来后先看连接是否还有资格交付这次结果，再看上一代何时撤下。"},
		{"按人检查是否仍然在架", "loads.names.delete", "if !confirmed || available[name]", "按作用域遍历已选择的名字。哪些会重新注册，哪些会从已加载集合中消失？"},
		{"撤下注册，保留选择", "registered.clear", "next[agent] = kept", "区分处理连接撤回时清空的注册记录，与等待下一份有效目录的选择记录。"},
	}},
	"liveclass": {[]string{"stale", "safe", "unsafe", "panic"}, [3]launchStep{
		{"先定保守的调度方式", "executionMode", "func ClassifyOffer", "只在查到定义并且它给出了并行判断时才尝试分类。找出所有退回独占的路径。"},
		{"先检查本步的资格", "toolStep", "if current != nil && current()", "对照本步已声明的定义和根注册表当前的对象。注意命中名字之后的第二个条件。"},
		{"只有明确的肯定才并行", "concurrencySafe", "mode = \"parallel\"", "分类器返回假值、调用抛出异常和没有分类器这三种情况最终如何进入调度？"},
	}},
	"secondlook": {[]string{"replace", "late", "deny", "allow"}, [3]launchStep{
		{"记录准备时拿到的定义", "visible", "captured := current", "先定位当前可见对象，再读独立的拒绝检查。缺少可见对象与直接被拒绝有何区别？"},
		{"等候策略和审批的结果", "serviceAsk", "if policy != nil", "在工具执行前停止一步。请求审批和用户答复之间，另一个会话可以刷新工具目录。"},
		{"回到执行入口重新查验", "capturedDefinition", "if !captured", "对照准备阶段捕获的对象和此刻查到的对象。原版不会用一个后来出现的对象填补空缺。"},
	}},
	"inflight": {[]string{"during", "before", "fresh", "failed"}, [3]launchStep{
		{"区分准备和执行", "dispatchedDefinition", "current() != selected", "核对原版已捕获的定义从哪里读取。为什么在途结果与执行前的再次查找使用不同函数？"},
		{"标记已进入工具体", "bodyInvoked", "serial, ok := selected.Print()", "执行前最后检查一次，随后标记已调用。等待工具返回期间同一名字可能已经重新注册。"},
		{"沿用原来的输出契约", "createSuccessResult", "return render(serial)", "结果跟随执行所用的定义校验和渲染。切换目录不会把旧结果送给另一份工具的渲染函数。"},
	}},
	"rootpath": {[]string{"hidden", "missing", "direct", "both"}, [3]launchStep{
		{"查当前根入口", "root.get", "range direct", "根入口可直接解析的名字不触发这次提前拒绝。先跟踪只向模型提供 run_code 的场景。"},
		{"辨认只能间接使用的工具", "registered", "range bindings", "根入口找不到时，原版还会查询工具是否已注册。比较程序内可用的 read 和虚构名字。"},
		{"普通未知名字仍经过策略", "refusal", "return \"unknown\"", "核对直接拒绝与普通未知名字的分叉。提前完成的调用不会触发执行前策略。"},
	}},
	"errorticket": {[]string{"ordinary", "program", "many"}, [3]launchStep{
		{"按拒绝类别拼接说明", "ToolNotFoundError", "if len(callable) > 0", "检查可调用入口列表为空与非空时的消息差别。原版只在间接调用被拒绝时附带入口。"},
		{"分开保留文本与分类", "toolErrorResult", "return ToolReceipt{", "查看原版怎样从异常构造失败结果。跟踪可读内容和机器可用的失败信息各从哪里来。"},
		{"让模型认出对应的调用", "tool_use_id", "func UnknownReceipt", "将 SDK 的错误码和消息序列化逻辑分开看。下一条模型请求用哪个字段匹配原来的调用？"},
	}},
}

// Each choice moves one boundary in the shop experiment. Derive the
// observation from the same Go functions that students complete.
func listingObservations(sample, mode string) (input, middle, result string) {
	switch sample {
	case "listingid":
		source := &learn.ListingSource{Active: &learn.ShopListing{Names: []string{"lookup", "label"}}}
		if mode == "late" {
			source.Active.Names = []string{"lookup"}
		}
		input = fmt.Sprintf("请求发出时目录 A %v，调用 label", source.Active.Names)
		held := learn.PinListing(source, "label")
		switch mode {
		case "same":
			middle = "模型答复时还是目录 A"
		case "lost":
			source.Active = nil
			middle = "店铺断开，当前目录为空"
		default:
			source.Active = &learn.ShopListing{Names: []string{"lookup", "label"}}
			middle = "重新发布目录 B [lookup label]"
		}
		result = "旧请求不可用"
		if held() {
			result = "旧请求可用"
		}
	case "loadmemory":
		selected := map[string][]string{"buyer": {"lookup", "label"}, "other": {"lookup"}}
		input = "买家 [lookup label] · 审计 [lookup]"
		items := []string{"label"}
		if mode == "offline" || mode == "empty" {
			items = nil
		}
		confirmed := mode != "offline"
		active := learn.KeepLoaded(selected, items, confirmed)
		middle = fmt.Sprintf("收到有效清单 %t · 本次目录 %v", confirmed, items)
		if mode == "returning" {
			middle += " → 随后重新上架 lookup"
			active = learn.KeepLoaded(active, []string{"lookup", "label"}, true)
		}
		result = fmt.Sprintf("买家 %v · 审计 %v", active["buyer"], active["other"])
	case "liveclass":
		live := mode != "stale"
		input = fmt.Sprintf("目录仍然有效 %t", live)
		calls := 0
		class := learn.ClassifyOffer(func() bool { return live }, func() bool {
			calls++
			if mode == "panic" {
				panic("classifier failed")
			}
			return mode == "safe"
		})
		middle = map[string]string{"stale": "旧分类器无权回答", "safe": "分类器明确允许", "unsafe": "分类器希望单独执行", "panic": "分类器抛出异常"}[mode]
		result = fmt.Sprintf("%s · 分类 %d 次", class, calls)
	case "secondlook":
		current, prints, reviews := mode != "late", 0, 0
		input = fmt.Sprintf("准备时有原定义 %t", current)
		outcome := learn.CheckTwice(func() bool { return current }, func() bool {
			reviews++
			current = mode != "replace"
			return mode != "deny"
		}, func() { prints++ })
		middle = fmt.Sprintf("策略 %d 次 · 允许 %t · 返回时有定义 %t", reviews, mode != "deny", current)
		result = fmt.Sprintf("%s · 打印 %d 次", outcome, prints)
	case "inflight":
		count := 0
		var live *learn.LabelEdition
		send := func() (int, bool) { count++; return count, mode != "failed" }
		newer := &learn.LabelEdition{Print: send, Render: func(n int) string { return fmt.Sprintf("新格式 #%d", n) }}
		old := &learn.LabelEdition{Print: func() (int, bool) {
			if mode == "during" {
				live = newer
			}
			return send()
		}, Render: func(n int) string { return fmt.Sprintf("旧格式 #%d", n) }}
		selected := old
		live = old
		if mode == "before" || mode == "fresh" {
			live = newer
		}
		if mode == "fresh" {
			selected = newer
		}
		input = map[string]string{"before": "调用前已换表", "during": "调用中切到新表", "fresh": "直接用新表发起请求", "failed": "打印服务返回失败"}[mode]
		receipt, ok := learn.FinishLabel(selected, func() *learn.LabelEdition { return live })
		middle = fmt.Sprintf("已触达打印机 %t · 结算时为新表 %t", count > 0, live == newer)
		if !ok {
			receipt = "没有回执"
		}
		result = fmt.Sprintf("%s · 调用 %d 次", receipt, count)
	case "rootpath":
		direct := []string{"run_code", "status"}
		bindings := []string{"read", "status"}
		name := map[string]string{"hidden": "read", "missing": "ghost", "direct": "run_code", "both": "status"}[mode]
		input = fmt.Sprintf("点名 %s · 可直接调用 %v", name, direct)
		middle = fmt.Sprintf("程序内部可用 %v", bindings)
		route := learn.RootPath(name, direct, bindings)
		result = route + " · 交给策略"
		if route == "binding" {
			result = route + " · 提前拒绝"
		}
	case "errorticket":
		direct := map[string][]string{"program": {"run_code"}, "many": {"quote", "status"}}[mode]
		receipt := learn.UnknownReceipt("label-7", "read", direct)
		input = fmt.Sprintf("点名 read · 允许提示的入口 %v", direct)
		middle = fmt.Sprintf("%s · %s · is_error=%t · %s", receipt.CallID, receipt.Class, receipt.IsError, receipt.Text)
		result = receipt.Code + " · 不列入口"
		if len(direct) > 0 {
			result = receipt.Code + " · 入口 " + strings.Join(direct, ", ")
		}
	}
	return
}
