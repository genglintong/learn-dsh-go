package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) workflowsExample(mode string) error {
	modes := map[string][]string{
		"flowinput":  {"ready", "empty", "wrong", "omitted"},
		"flowmeta":   {"ready", "gap", "plan", "single"},
		"flowreturn": {"done", "none", "fault", "stop"},
		"flowclip":   {"whole", "head", "short", "half"},
		"flowslots":  {"auto", "one", "many", "manual"},
		"flowquota":  {"retry", "full", "two"},
		"flowlane":   {"fast", "slow", "both"},
		"flowshape":  {"price", "typo", "wrong"},
		"flowunion":  {"decimal", "whole", "none"},
		"flowroute":  {"local", "inherit", "empty"},
		"flowcommit": {"retry", "first", "reject"},
		"flowguard":  {"done", "invalid", "empty"},
		"flowjob":    {"busy", "other", "returned"},
		"flowonce":   {"inline", "poll", "missed"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown workflows mode")
	}
	switch d.Sample {
	case "flowinput":
		d.flowinputExample(mode)
	case "flowmeta":
		d.flowmetaExample(mode)
	case "flowreturn":
		d.flowreturnExample(mode)
	case "flowclip":
		d.flowclipExample(mode)
	case "flowslots":
		d.flowslotsExample(mode)
	case "flowquota":
		d.flowquotaExample(mode)
	case "flowlane":
		d.flowlaneExample(mode)
	case "flowshape":
		d.flowshapeExample(mode)
	case "flowunion":
		d.flowunionExample(mode)
	case "flowroute":
		d.flowrouteExample(mode)
	case "flowcommit":
		d.flowcommitExample(mode)
	case "flowguard":
		d.flowguardExample(mode)
	case "flowjob":
		d.flowjobExample(mode)
	case "flowonce":
		d.flowonceExample(mode)
	}
	return nil
}

func (d *example) flowinputExample(mode string) {
	m := map[string]any{"name": "order", "description": "sum"}
	switch mode {
	case "empty":
		m["name"] = ""
	case "wrong":
		m["name"] = 7
	case "omitted":
		delete(m, "description")
	}
	in := map[string]any{"script": "return 42", "meta": m}
	d.Input = fmt.Sprint(m)
	result := "进入内容检查"
	if !learn.WorkflowFields(in) {
		result = "拒绝输入"
	}
	d.add("body", "先找脚本", "script", "in[\"script\"].(string)", "检查函数体能否作为文本交给解析器。暂时不用运行脚本，也不必创建工作流。", fmt.Sprint(in["script"]))
	d.add("description", "再找必填字段", "meta", "meta, ok := in[\"meta\"]", "名字和说明在同一对象中。空字符串的类型仍然正确，下一关才判断它是否可用。", fmt.Sprintf("名称 %T · 说明 %T", m["name"], m["description"]))
	d.add("shape", "决定是否继续", "args", "return true", "这一关只检查所需字段的形状。真实工具还会核对业务参数与是否请求后台执行。", result)
}

func (d *example) flowmetaExample(mode string) {
	name := "order"
	phases := []string{"quote", "sum"}
	switch mode {
	case "plan":
		name = ""
	case "gap":
		phases[1] = ""
	case "single":
		phases = nil
	}
	d.Input = fmt.Sprintf("名称 %q · 阶段 %q", name, phases)
	bad := learn.PlanTitle(name, "sum", phases)
	result := "准备脚本"
	if bad < 0 {
		result = "补充工作流说明"
	} else if bad > 0 {
		result = fmt.Sprintf("第 %d 个阶段缺标题", bad)
	}
	d.add("name", "先核对整份说明", "validateMetaShape", "if name == \"\"", "入口已经确认类型，现在检查名字是不是空串。若这里出错，就不应该用它启动子会话。", fmt.Sprintf("名字有效 %t", name != ""))
	d.add("phase", "逐一检查阶段标题", "entry.title", "for i, title := range phases", "练习用从一开始的位置告诉读者缺了第几项，原版会同时给出从零开始的字段下标。", fmt.Sprintf("阶段 %d 个 · 检查返回 %d", len(phases), bad))
	d.add("parse", "交给脚本解析器", "assertBodyParses", "return 0", "说明通过后才能继续解析脚本。工作流编号和持久化记录在更靠后的步骤中才出现。", result)
}

func (d *example) flowreturnExample(mode string) {
	reason, value := "completed", "42"
	switch mode {
	case "none":
		value = ""
	case "fault":
		reason = "error"
	case "stop":
		reason = "cancelled"
	}
	d.Input = fmt.Sprintf("值 %q · 终态 %s", value, reason)
	result := learn.FinishPlan(reason, value)
	d.add("reason", "读取结束原因", "drive", "switch reason", "值和终态可能同时存在。先看这次执行因为什么停下，才能决定是否允许拿走结果。", reason)
	d.add("json", "观察候选值", "materializeResult", "if value == \"\"", "没有显式返回时用 JSON 空值表示。练习的空串是占位符，真实的空字符串编码后会带引号。", fmt.Sprintf("候选 %q", value))
	d.add("finish", "只交付合法的一支", "stopReasonError", "return \"RUN_FAILED\"", "错误或取消有各自的身份，两者都不能连同临时值一起交给下一步计算。", result)
}

func (d *example) flowclipExample(mode string) {
	limit := map[string]int{"whole": 4, "head": 3, "short": 1, "half": 2}[mode]
	s := "价🍐7"
	d.Input = fmt.Sprintf("%s · 上限 %d", s, limit)
	preview, rest := learn.PreviewJSON(s, limit)
	d.add("unit", "选定单位", "maxResultChars", "units := utf16.Encode", "这里故意只取结果的一段，先看字节数和码点数为何都不能替代原版的字符计数。", fmt.Sprintf("%d 字节 · %d 个码点", len(s), len([]rune(s))))
	d.add("cut", "停在指定位置", "renderResult", "n := min(max(0, limit)", "梨占两个码元。停在中间时 Go 解码会用替代字符显示不完整的代理项。", fmt.Sprintf("保留 %d 个码元", 4-rest))
	d.add("tail", "额外显示省去多少", "jobOutcomeOf", "return head, len(units) - n", "裁剪只发生在展示层，程序拿到的业务值保持完整。后台交付使用同样的渲染规则。", fmt.Sprintf("%s · 余 %d", preview, rest))
}

func (d *example) flowslotsExample(mode string) {
	cores, configured := 8, 0
	switch mode {
	case "one":
		cores = 1
	case "many":
		cores = 32
	case "manual":
		configured = 20
	}
	slots := learn.AgentSlots(cores, configured)
	d.Input = fmt.Sprintf("并行能力 %d · 手动值 %d", cores, configured)
	d.add("choice", "判断要不要推算", "availableParallelism", "if configured > 0", "指定正整数时尊重调用者的并发限制。只有自动选择时才需要知道当前可用的并行度。", fmt.Sprintf("自动 %t", configured == 0))
	d.add("reserve", "为宿主保留余量", "acquireSlot", "remaining := cores - 2", "自动算法先预留两份能力。即使只剩一个核心，也得让至少一个任务有机会开始。", fmt.Sprintf("自动候选 %d", cores-2))
	d.add("clamp", "数能同时工作的成员", "releaseSlot", "return min(16, max(1, remaining))", "同时占用名额的成员数量有上限。一个成员结束并归还名额后，队首即可继续。", fmt.Sprintf("%d 个空位", slots))
}

func (d *example) flowquotaExample(mode string) {
	valid := []bool{false, true, true}
	limit := 1
	if mode == "full" {
		valid[0] = true
	}
	if mode == "two" {
		valid = []bool{true, false, true}
		limit = 2
	}
	d.Input = fmt.Sprintf("通过检查 %v · 总额 %d", valid, limit)
	ids := learn.MemberNumbers(valid, limit)
	d.add("ticket", "保留每个请求的位置", "assertObjectJsonSchema", "ids := make([]int, len(valid))", "无论规则正确与否，发起请求的脚本都在等一个答复。先给每个请求保留位置。", fmt.Sprintf("待答复 %d 个", len(valid)))
	d.add("charge", "先验证再扣额", "maxTotalAgents", "if !ok || started >= limit", "只有合格且没有超过总额的请求才能递增成员序号。失败的位置保留零，便于找回原请求。", fmt.Sprintf("第一项通过 %t · 可用总额 %d", valid[0], limit))
	d.add("member", "分配连续的成员号", "startChild", "ids[ticket] = started", "位置表示发给哪一次请求，数字表示实际受理的第几个成员。第一项失败时两者会错开。", fmt.Sprint(ids))
}

func (d *example) flowlaneExample(mode string) {
	prev := []int{0, 0}
	ready := map[string][]int{"fast": {1, 1}, "slow": {0, 0}, "both": {0, 1}}[mode]
	first := learn.AdvanceLane(prev, ready[:1])
	next := learn.AdvanceLane(first, ready[1:])
	d.Input = fmt.Sprintf("依次就绪的下标 %v", ready)
	d.add("two", "并行发出请求", "parallel", "next := slices.Clone(entered)", "两个位置对应输入中的两件商品。复制旧进度，便于区分上一轮的观察和下一轮的新状态。", fmt.Sprint(prev))
	d.add("resume", "只推进一个分支", "childResult", "for _, lane := range ready", "收到谁的答复就推进谁。下一次等到的可能还是同一件商品的下一道工序。", fmt.Sprint(first))
	d.add("order", "用原下标保留位置", "pipeline", "next[lane]++", "每条分支有自己的阶段，完成先后只影响什么时候继续，不改变它在最终数组里的位置。", fmt.Sprintf("进度 %v", next))
}

func (d *example) flowshapeExample(mode string) {
	root := "object"
	keys := []string{"price", "qty"}
	must := []string{"price"}
	if mode == "typo" {
		must[0] = "cost"
	}
	if mode == "wrong" {
		root = "array"
	}
	d.Input = fmt.Sprintf("%s · 需要 %v", root, must)
	result := "可启动"
	if !learn.RequiredKeys(root, keys, must) {
		result = "拒绝规则"
	}
	d.add("root", "先确定最外层", "assertObjectJsonSchema", "if root != \"object\"", "子任务交回的是一张有字段名的表单。先核对根节点，再判断各字段的值要满足什么条件。", root)
	d.add("declared", "把声明与要求并排", "checkObjectSchemaTail", "for _, key := range required", "把需要的键逐项带回声明表。即使还没有输出值，也能发现规则自身的拼写错误。", fmt.Sprintf("已声明 %v · 必填 %v", keys, must))
	d.add("before", "决定是否启动", "UNSUPPORTED_SCHEMA", "return true", "不支持的规则由调用方先修好。等子任务给出答案后才发现规则无法执行会白白耗费一次调用。", result)
}

func (d *example) flowunionExample(mode string) {
	matches := map[string][]bool{"decimal": {false, true}, "whole": {true, true}, "none": {false, false}}[mode]
	d.Input = map[string]string{"decimal": "7.5", "whole": "7", "none": "字符串 7"}[mode]
	result := "拒绝"
	if learn.SingleBranch(matches) {
		result = "接受"
	}
	d.add("integer", "先问是不是整数", "checkValue", "hits := 0", "保留一个独立计数器。整数这一支即使成功也不能提前退出，因为还有第二支尚未检查。", fmt.Sprintf("整数 %t", matches[0]))
	d.add("number", "再问是不是普通数字", "oneOf", "if match", "整数也属于数值。一个数字可能同时满足两条规则，两个成功在这里意味着选择有歧义。", fmt.Sprintf("整数 %t · 数字 %t", matches[0], matches[1]))
	d.add("single", "只接收唯一解释", "validateJsonSchemaValue", "return hits == 1", "只有恰好一支成功才能记录。零次和两次都留给当前子会话更正，不写入父会话。", result)
}

func (d *example) flowrouteExample(mode string) {
	parent := "base"
	local := "unit"
	var requested *string
	if mode != "inherit" {
		requested = &local
	}
	if mode == "empty" {
		local = ""
	}
	d.Input = fmt.Sprintf("父模型 %s · 提出覆盖 %t", parent, requested != nil)
	member := learn.MemberModel(parent, requested)
	if member == "" {
		member = "拒绝"
	}
	sibling := learn.MemberModel(parent, nil)
	d.add("option", "读取可选值", "readAgentOptions", "if requested == nil", "在 Go 里用指针区分没有提供覆盖和明确提交了一个空串。前者才使用父模型。", fmt.Sprintf("沿用 %t", requested == nil))
	d.add("route", "只选本次激活的路由", "agentOptions", "local := *requested", "子任务得到自己的请求信息。显式空值保留到校验处拒绝，以免悄悄换回默认模型。", member)
	d.add("sibling", "再开一个普通子任务", "delivery", "return parent", "同一个父会话再分配一次任务。它的默认选择不应受上一次询价影响。", member+" · "+sibling)
}

func (d *example) flowcommitExample(mode string) {
	ok1, ok2 := mode == "first", mode != "reject"
	d.Input = fmt.Sprintf("第一次成功 %t · 第二次成功 %t", ok1, ok2)
	first := learn.AcceptReport("", "7", ok1)
	second := learn.AcceptReport(first, "9", ok2)
	result := "未提交"
	if second != "" {
		result = "保留 " + second
	}
	d.add("stage", "内层提交候选值", "staged", "func AcceptReport", "第一次工具调用已经给出合格单价。此时外层程序仍可能失败，先把它看作候选值。", "候选 7")
	d.add("outer", "外层决定本次是否生效", "pending", "if !outerOK", "外层报错需要舍弃临时对象，随后可以重试。外层成功时，当前激活已经有最终答案。", fmt.Sprintf("已保存 %q", first))
	d.add("keep", "检查第二次结果", "concludeTurn", "if saved != \"\"", "第二次调用只有在上次未提交时才有机会生效。已经交回的报告必须保持稳定。", result)
}

func (d *example) flowguardExample(mode string) {
	calls := []string{"early", "recorded", "late"}
	if mode == "invalid" {
		calls[1] = "invalid"
	}
	if mode == "empty" {
		calls = calls[1:]
	}
	d.Input = strings.Join(calls, " · ")
	out := learn.AllowedEffects(calls)
	d.add("queue", "把动作排成一列", "guard", "end := len(calls)", "先按请求顺序观察。提交前的写入、提交本身和以后的写入是三种不同的时机。", d.Input)
	d.add("guard", "遇到合格提交后停手", "pending", "if name == \"recorded\"", "只有通过校验的结果会阻止后续操作。失败的提交仍允许当前孩子更正自己的答案。", fmt.Sprintf("放行 %d 个", len(out)))
	d.add("file", "观察实际能执行的动作", "acceptsInput", "return slices.Clone(calls[:end])", "最后核对副作用本身。外部输入也有独立的接收条件，本例只显示本轮工具的决定。", strings.Join(out, " · "))
}

func (d *example) flowjobExample(mode string) {
	owner := "A"
	live := []string{"A"}
	if mode == "other" {
		owner = "B"
	}
	if mode == "returned" {
		live = nil
	}
	d.Input = fmt.Sprintf("申请人 %s · 活跃 %v", owner, live)
	result := "拒绝登记"
	if learn.ClaimJob(owner, live, 1) {
		result = "登记成功"
	}
	d.add("owner", "找到申请者", "startBackgroundRun", "used := 0", "先确认是谁提出请求。后台工作交给作业服务后仍要按发起会话计算名额。", owner)
	d.add("live", "只计同一所有者", "JOB_LIMIT_REACHED", "if id == owner", "后台命令和工作流共用上限。其他人的任务与已经退出的工作都不应占这一个名额。", fmt.Sprintf("活跃所有者 %v", live))
	d.add("open", "判断能否创建工作流", "dispose", "return used < limit", "登记失败时不启动成员。登记成功后，取消、等待和资源清理才由这条作业接手。", result)
}

func (d *example) flowonceExample(mode string) {
	inline, delivered := mode != "poll", mode != "missed"
	d.Input = fmt.Sprintf("内联 %t · 已交付 %t", inline, delivered)
	one, two := learn.CollectReturn("42", inline, delivered)
	show := func(x string) string {
		if x == "" {
			return "空"
		}
		return x
	}
	d.add("notice", "查看通知是否真的带走正文", "inlineCompletionNotice", "if inline && delivered", "允许带上结果与已经交付是两件事。没有带走正文的提醒不能提前清空结果槽。", fmt.Sprintf("已消费 %t", inline && delivered))
	d.add("first", "第一次主动读取", "readJob", "first := result", "若正文仍在，第一次读取将它取出。实际作业还会保留终态供后续查询。", show(one))
	d.add("second", "第二次只查状态", "readBody", "return first, result", "并排显示两次主动读取的正文。两次都为空时还要看通知，才能判断之前是否已经领走。", show(one)+" · "+show(two))
}
