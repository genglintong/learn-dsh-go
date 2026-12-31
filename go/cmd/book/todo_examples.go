package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/internal/progress"
	"dsh-lesson/learn"
)

func (d *example) todoExample(mode string) error {
	modes := map[string][]string{
		"checklist": {"dupe", "blank", "parallel", "serial", "none", "pending"},
		"turnscope": {"turn", "write", "done", "notice", "tool"},
		"excerpt":   {"seven", "six", "three", "ten", "all"},
		"keyorder":  {"keys", "array", "nested", "type", "prefix"},
		"streak":    {"ignored", "success", "failed", "third", "fourth", "other"},
		"twoclocks": {"together", "six", "seven", "hidden", "blocked"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown todo mode")
	}
	switch d.Sample {
	case "checklist":
		d.checklistExample(mode)
	case "turnscope":
		d.turnscopeExample(mode)
	case "excerpt":
		d.excerptExample(mode)
	case "keyorder":
		d.keyorderExample(mode)
	case "streak":
		d.streakExample(mode)
	case "twoclocks":
		d.twoclocksExample(mode)
	}
	return nil
}

func (d *example) checklistExample(mode string) {
	old := []learn.Todo{{Task: "keep", Status: "completed"}}
	proposal := []learn.Todo{{Task: " read ", Status: "in_progress"}, {Task: "test", Status: "in_progress"}}
	parallel := mode == "parallel"
	switch mode {
	case "blank":
		proposal[1].Task = " "
	case "dupe":
		proposal[1].Task = "read"
	case "none":
		proposal = nil
	case "pending":
		proposal = proposal[:1]
		proposal[0].Status = "pending"
	}
	d.Input = fmt.Sprintf("旧表 keep · 提交 %q · 并行 %t", proposal, parallel)
	d.add("new", "准备候选清单", "parameters", "next := make(", "整张清单一起替换。先分配另一份切片，后面失败时原来的内容还留着。", fmt.Sprintf("提交 %d 条", len(proposal)))
	next, ok := learn.ReplaceList(old, proposal, parallel)
	d.add("rules", "按行核对再查总数", "toTodoList", "for _, item := range proposal", "先处理空白和重复项。列表为空也可以提交，此时循环会跳过全部逐行检查。", fmt.Sprintf("并行 = %t", parallel))
	at, result := "return next, true", "替换 · "
	if !ok {
		at, result = "return old, false", "拒绝 · "
	}
	if mode != "dupe" && mode != "blank" {
		d.add("many", "是否允许多项同时进行", "allowParallelInProgress", "if !parallel && active > 1", "只处理超过一个的情况。让所有任务都保持待办状态，校验也能通过。", fmt.Sprintf("允许提交 = %t", ok))
	}
	var names []string
	for _, item := range next {
		names = append(names, item.Task)
	}
	if len(names) == 0 {
		names = []string{"待办 0"}
	}
	d.add("store", "最后才决定当前清单", "todo/write", at, "接受更新后整表写入。出现任何错误，原先面板上的清单就继续保留。", result+strings.Join(names, " "))
}

func (d *example) turnscopeExample(mode string) {
	var c learn.TodoClock
	d.Input = "写入未完清单 → 一次回复 → 新回合"
	c = c.Advance("write-open")
	d.add("start", "同一份写入供两处读取", "unfinishedTodos", `case "write-open"`, "面板接收整表。提醒还要判定列表里是否存在尚未结束的工作。", fmt.Sprintf("显示 %t · 未完 %t", c.Visible, c.Open))
	c = c.Advance("assistant/message")
	d.add("reply", "完成一次助手消息", "assistantMessagesSinceAnchor", "c.Replies++", "回合最后的文字回答也是助手消息。只要有未完成工作就会计入这次回复。", fmt.Sprintf("次数 %d", c.Replies))
	c = c.Advance("turn/start")
	d.add("turn", "进入下一回合", "turn/start", "c.Visible = false", "界面恢复到初始状态，提醒单独保存着上一份清单和自写入以来的回复数。", fmt.Sprintf("显示 %t · 未完 %t · 次数 %d", c.Visible, c.Open, c.Replies))
	last := map[string]string{"turn": "assistant/message", "tool": "tool/result", "write": "write-open", "done": "write-done", "notice": "todo-reminder"}[mode]
	if mode == "notice" {
		c = c.Advance("assistant/message")
	}
	c = c.Advance(last)
	visible, open := "面板空", "已结束"
	if c.Visible {
		visible = "有清单"
	}
	if c.Open {
		open = "未完成"
	}
	anchor, ref := "return c", "assistantMessagesSinceAnchor"
	if last != "tool/result" {
		anchor = fmt.Sprintf("case %q", last)
	}
	if mode == "write" || mode == "done" {
		ref = "unfinishedTodos"
	}
	d.add("last", "接着处理 "+last, ref, anchor, "只看来源与事件种类。普通工具回执不会增加回复数，重新提交清单才会替换任务。", fmt.Sprintf("%s · %s · %d", visible, open, c.Replies))
}

func (d *example) excerptExample(mode string) {
	cost := []int{1, 3, 4, 2, 5}
	budget := map[string]int{"seven": 7, "six": 6, "three": 3, "ten": 10, "all": 15}[mode]
	d.Input = fmt.Sprintf("行成本 %v · 首个未完成下标 2 · 剩余 %d", cost, budget)
	lo, hi := learn.AroundOpen(cost, 2, budget)
	d.add("room", "固定提示已预留", "MIN_REMINDER_CHARS", "func AroundOpen(", "额度已扣除固定说明和遗漏标记，格子里的每个数已经包含这一行前面的换行。", fmt.Sprintf("可用 %d", budget))
	d.add("anchor", "首先看当前任务", "take", "room < cost[first]", "当前这项要四格。如果它都放不下，就不要跳过去选陌生的短行来凑数。", fmt.Sprintf("首项能放下 %t", budget >= cost[2]))
	at, chosen := "return 0, 0", "只留说明"
	if hi > lo {
		d.add("left", "尝试刚刚完成的任务", "adjacent", "if lo > 0 &&", "对照六格和七格。刚够装下前一项时，原先能看到的后一项反而可能放不下了。", fmt.Sprintf("前项被保留 %t", lo < 2))
		d.add("right", "向右扩展再补左侧", "adjacent", "for hi < len(cost)", "两边都只保留连续的行。越过某一项寻找更短的远处任务会失去相邻关系。", fmt.Sprintf("右边界 %d", hi))
		at, chosen = "return lo, hi", strings.Trim(fmt.Sprint(cost[lo:hi]), "[]")
	}
	d.add("result", "得到原清单的一个连续片段", "renderReminder", at, "下标从零开始，右边界本身不包含在片段里。展示时每条任务仍须使用原行号。", fmt.Sprintf("[%d:%d] · %s", lo, hi, chosen))
}

func (d *example) keyorderExample(mode string) {
	pairs := map[string][2]string{
		"keys":   {`{"file_path":"f","offset":1}`, `{"offset":1.0,"file_path":"f"}`},
		"nested": {`{"a":[{"x":1,"y":"2"}]}`, `{"a":[{"y":"2","x":1}]}`},
		"array":  {`{"a":[1,2]}`, `{"a":[2,1]}`},
		"type":   {`{"a":1}`, `{"a":"1"}`},
		"prefix": {`{"a":"prefix-left"}`, `{"a":"prefix-right"}`},
	}
	a, b := pairs[mode][0], pairs[mode][1]
	d.Input = a + " 与 " + b
	d.add("decode", "先解成对象", "sortJsonValue", "json.Unmarshal(", "逐字符比较会被空格和对象键的顺序影响。数组仍要保留原来的先后关系。", fmt.Sprintf("原文相同 %t", a == b))
	d.add("left", "第一个对象重新编码", "canonicalize", "left, ok := normalize", "本题使用英文键。真实工具还会处理数字属性名、负零和不同语言的排序规则。", progress.Canonical(a))
	d.add("right", "第二个对象重新编码", "canonicalize", "right, valid := normalize", "只调整对象键的顺序，保留类型、数组的先后和路径里有意义的空格。", progress.Canonical(b))
	result := "参数不同"
	if learn.SameCall(a, b) {
		result = "同一组参数"
	}
	d.add("same", "比较完整的参数", "JSON.stringify", "return ok && valid", "截短内容只服务于显示。用预览做比较时，很容易误报来自两个不同目录的调用。", result)
}

func (d *example) streakExample(mode string) {
	s := learn.Streak{Key: "read:a", N: 1}
	mid, ignored, restart, failed := "todo", true, false, false
	switch mode {
	case "success", "failed":
		mid, restart, failed = "wait", true, mode == "failed"
	case "other":
		mid, ignored = "read:b", false
	case "third", "fourth":
		mid, ignored = "read:a", false
	}
	d.Input = fmt.Sprintf("read:a → %s（失败 %t）→ read:a", mid, failed)
	if mode == "fourth" {
		d.Input += " → read:a"
	}
	d.add("first", "已经读了一次", "tracked", "func (s Streak) Hit(", "计数属于当前运行中的 Agent。第一次读取已经记录了工具名和完整的参数。", "read:a × 1")
	s, _ = s.Hit(mid, ignored, restart, failed)
	d.add("restart", "先判断是否成功重置", "observe", "if restart && !failed", "本例让等待和记账都命中排除规则，等待成功时先归零。这一步的先后不能交换。", fmt.Sprintf("本次之后计数 %d", s.N))
	if mode == "fourth" {
		s, _ = s.Hit("read:a", false, false, false)
	}
	d.add("same", "再次请求读取同一份文件", "observe", "if key != s.Key", "被忽略的记账操作不改变原有状态，换文件则会从一开始重新数。", fmt.Sprintf("之前的键 %q", s.Key))
	s, note := s.Hit("read:a", false, false, false)
	label := map[string]string{"": "无", "gentle": "短提示", "detail": "详细提示"}
	d.add("threshold", "检查是否刚好命中阈值", "observe", "switch s.N", "本例阈值为二和三。第四次没有新提示，程序仍然允许工具完成这次读取。", fmt.Sprintf("%s × %d · %s", s.Key, s.N, label[note]))
}

func (d *example) twoclocksExample(mode string) {
	r := []string{"b"}
	inbox := []string{"repeat-tool-reminder"}
	c := learn.TodoClock{Open: true, Replies: 2}
	if mode == "six" {
		r[0] = "c"
		inbox = nil
	}
	if mode == "seven" {
		r[0] = "d"
		c.Replies = 1
	}
	allowed, accepted := mode != "hidden", mode != "blocked"
	d.Input = fmt.Sprintf("回执 %s · 收件箱 %d 条 · 回复 %d 次 · 工具可用 %t", r[0], len(inbox), c.Replies, allowed)
	d.add("tools", "所有调用已经结算", "additionalContexts", "func NextInput(", "先让全部工具结果就位。此时已经收集到的提醒将进入下一步收件箱。", r[0])
	d.add("admit", "这一步可以交给模型吗", "agent/pre-step", "if !accepted", "只有准入成功才能构造这份请求。拒绝时没有本次发送的提醒，也不能提前清计数。", fmt.Sprintf("accepted = %t", accepted))
	at, result := "return nil", "步骤被拒绝"
	if accepted {
		d.add("inbox", "追加已领取的提醒", "next-step", "out = append(out, inbox...)", "重复调用提醒来自上一批工具。它比在本步骤检查时才决定追加的任务提醒更早。", fmt.Sprintf("收件箱 %v", inbox))
		d.add("todo", "核对清单是否该出现", "projectionHandle", "if allowed && tasks.Open", "用户是否还看得见上一轮的面板不影响这个判断。工具隐藏时不再建议调用它。", fmt.Sprintf("达到间隔 %t", c.Replies >= 2))
		at, result = "return out", strings.Join(learn.NextInput(r, inbox, c, 2, allowed, accepted), " → ")
	}
	d.add("next", "本次新增内容的顺序", "projectionHandle", at, "模型看见的是刚刚执行完的工具结果，以及通过本步检查之后可以交付的上下文。", result)
}
