package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

// The reader uses the Go exercises themselves. Command execution and disk
// effects belong to the isolated TestReviewBoundary lab, never an HTTP form.
func (d *example) hookExample(mode string) error {
	options := map[string][]string{
		"verdict":   {"deny", "ask", "allow"},
		"redact":    {"post", "pre", "cancel", "ok"},
		"hints":     {"all", "middle", "first"},
		"propose":   {"move", "block", "empty"},
		"stopping":  {"block", "arrived", "done", "cap"},
		"residency": {"late", "live", "end"},
	}
	modes := options[d.Sample]
	if len(modes) == 0 {
		return errors.New("unknown hook example")
	}
	if mode == "" {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown hook mode")
	}
	switch d.Sample {
	case "verdict":
		d.verdictDemo(mode)
	case "redact":
		d.effectDemo(mode)
	case "hints":
		d.hintDemo(mode)
	case "propose":
		d.proposeDemo(mode)
	case "stopping":
		d.stoppingDemo(mode)
	case "residency":
		d.residencyDemo(mode)
	}
	return nil
}

func (d *example) verdictDemo(mode string) {
	d.Input = "write · 三个检查命令依次返回"
	checks := []learn.HookVerdict{{Choice: "ask", Reason: "确认", Hint: "审查"}, {Choice: "block", Reason: "格式", Hint: "格式"}, {Choice: "deny", Reason: "测试", Hint: "测试"}}
	if mode != "deny" {
		checks[1] = learn.HookVerdict{Choice: "allow"}
		checks[2] = learn.HookVerdict{Choice: "pass"}
	}
	if mode == "allow" {
		checks[0] = learn.HookVerdict{Choice: "allow"}
	}
	d.add("match", "匹配工具名", "runPoint", "for _, out := range inputs", "先选匹配 write 的处理器。下面每一次都要留下独立的执行结果。", "匹配 3 个")
	for i, c := range checks {
		state := learn.MergeReviews(checks[:i+1])
		key, anchor := "rank", "switch out.Choice"
		if i == 0 {
			key, anchor = "parseHookOutput", "next := 0"
		}
		if i == 2 {
			key, anchor = "appendHookResult", "if next == 0"
		}
		d.add("handler", fmt.Sprintf("第 %d 个处理器", i+1), key, anchor, "保留各次结论。更强要求出现时清空早先的理由，弱意见不能覆盖强意见。", c.Choice+" → "+state.Action)
	}
	out := learn.MergeReviews(checks)
	reason := strings.ReplaceAll(out.Reason, "\n\n", " / ")
	if reason == "" {
		reason = "无"
	}
	d.add("policy", "计算最终要求", "mergeHookOutputs", "return HookReport", "只展示最强级别的理由。三个处理器的提示仍按顺序收集，是否使用由触发点决定。", out.Action+" · "+reason)
}

func (d *example) effectDemo(mode string) {
	d.Input = "向不存在的 note 写入 draft"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	disk := "没有文件"
	d.add("gate", "先判执行权", "prepare", "if !deny", "拒绝时跳过写入，已有的拒绝结果也可以接受后置检查。", map[bool]string{true: "前置拒绝", false: "允许进入工具"}[mode == "pre"])
	result := learn.ReviewWrite(ctx, mode == "pre", func() harness.ToolOutput {
		disk = "文件 draft"
		d.add("effect", "执行一次写入", "postToolPayload", "result = write()", "小练习用变量表示文件。实际程序传给检查器的是执行后的文本，不包括差异对象。", disk)
		return harness.ToolOutput{Text: "ok", Meta: map[string]any{"draft": true}}
	}, func(text string) string {
		d.add("project", "检查器收到什么", "PostToolUse", "inspect(result.Text)", "前置拒绝的错误和已写入的成功文本都会来到这里。", text)
		if mode == "post" {
			return "重新检查"
		}
		if mode == "cancel" {
			cancel()
		}
		return ""
	})
	delivered := result.Text
	if result.Code != "" {
		delivered = string(result.Code)
	}
	d.add("replace", "检查交付内容", "postExecute", "result = harness.ToolOutput{", "替换结果时要丢掉原来的成功详情。它不会替你撤回已完成的写入。", fmt.Sprintf("成功元数据 %d 份", len(result.Meta)))
	d.add("publish", "并排看磁盘与结果", "complete", "if ctx.Err()", "等待外部程序期间可能发生取消。发布之前还要检查一次上下文。", disk+" · "+delivered)
}

func (d *example) hintDemo(mode string) {
	d.Input = "a 有两条提示，b 没有，c 有一条"
	bad := map[string]string{"first": "a", "middle": "b"}[mode]
	var committed, groups []string
	d.add("ready", "谁先交付", "commitReady", "for _, id := range order", "c 即使最早完成，也要等 a 和 b。决定顺序的是调用数组。", "a → b → c")
	err := learn.PublishBatch([]string{"a", "b", "c"}, map[string][]string{"a": {"一", "二"}, "c": {"三"}}, func(id string) error {
		if id == bad {
			d.add("fail", "追加失败", "BatchSettlement", "failure = commit(id)", "这次结果没有提交。停止收集，但前面成功的提示仍然有效。", "写入 "+id+" 失败")
			return errors.New("disk full")
		}
		committed = append(committed, id)
		d.add("commit", "先记工具结果", "BatchSettlement", "failure = commit(id)", "此时只把提示留在临时切片，不能插到后一个工具结果前面。", strings.Join(committed, " "))
		return nil
	}, func(blocks []string) error {
		groups = append(groups, strings.Join(blocks, "+"))
		d.add("inputs", "保留同一条消息", "contextFrom", "enqueue(blocks)", "加号只表示两个文本块属于同一次调用，消息来源是钩子。", strings.Join(groups, " "))
		return nil
	})
	note := "结果在前，提示在后。下一步才能认领这些消息。"
	if err != nil {
		note = "交付已提交部分之后还要返回原错误。失败的调用没有提示。"
	}
	d.add("next", "核对结果与提示", "additionalContexts", "return failure", note, idList(committed)+" · "+idList(groups))
}

func (d *example) proposeDemo(mode string) {
	d.Input = "检查过程中，宿主可以改变工作目录"
	inbox, user, cwd := []string{"init"}, "ready", "root"
	if mode == "empty" {
		inbox, user, cwd = nil, "", ""
	}
	d.add("init", "只添加上下文", "SessionStart", "claimed := *queue", "启动钩子可以放入一条说明。它自己不能发起模型调用。", "收件箱 "+idList(inbox))
	d.add("claim", "先取本步输入", "claim", "*queue = nil", "认领以后，随后到达的通知进入新的队列，不会改写处理器收到的字符串。", "问题 "+user)
	out := learn.ProposeInput(&inbox, user, func(text string) (bool, string) {
		d.add("inspect", "检查一段连续文本", "promptPayload", "strings.Join(claimed", "按输入顺序拼接，图片与稍后生成的提示不参与。", text)
		if mode == "move" {
			cwd = "pkg"
			inbox = append(inbox, "moved")
		}
		return mode != "block", "test"
	}, func() string {
		d.add("snapshot", "快照读取当前值", "preStep", "current := snapshot()", "模型可以看到新的目录。通知还在队列里，下一步才会交给输入检查。", "目录 "+cwd)
		return cwd
	})
	value := "本步 " + idList(out.Messages) + " · 待处理 " + idList(inbox)
	note := "检查通过后，把附加提示放在本步输入最后。"
	if !out.Enter {
		value = "blocked · 没有模型请求"
		note = "本批已认领且被拒绝。不能把它自动送回队列。"
	}
	if out.Checked == "" {
		value = "无需输入检查 · 交付结果"
		note = "没有新的用户内容，处理器直接放行工具结果。"
	}
	d.add("propose", "决定是否进入模型", "UserPromptSubmit", "if len(claimed) > 0", note, value)
}

func (d *example) stoppingDemo(mode string) {
	d.Input = "已经得到一个可作为答案的回复"
	pending := ""
	d.add("end", "结束当前步骤", "turn", "if pending()", "没有新消息才准备停止。这个时点还不能直接宣布整个回合完成。", "step/end · 待处理 0")
	more, err := learn.ContinueAfterStop(mode == "cap", func() bool { return pending != "" }, func() (bool, string) {
		d.add("check", "检查停止条件", "stopPayload", "blocked, reason := stop()", "原版传入 stop_hook_active 为 false。钩子自己的退出条件仍要明确。", "调用 Stop")
		if mode == "arrived" {
			pending = "新消息"
		}
		return mode == "block" || mode == "cap", "请核验"
	}, func(text string) error {
		pending = text
		d.add("steer", "把理由送入下一步", "steer", "enqueue(reason)", "拒绝停止时把纠正意见作为同一回合的一条新输入。", pending)
		return nil
	})
	value := "回合完成"
	anchor := "return pending(), nil"
	note := "检查通过也要重新查看队列，期间可能有人补充了一条消息。"
	if more {
		value = "同一回合 · " + pending
	}
	if err != nil {
		value = err.Error() + " · 不再追加"
		anchor = "if last"
		note = "这里是教学版的轮数上限。固定版本的原版需要钩子自行限制重复次数。"
	}
	d.add("continue", "是否还有一步", "Stop", anchor, note, value)
}

func (d *example) residencyDemo(mode string) {
	d.Input = "给 price 的检查结果到达了"
	old := &learn.WorkerVisit{Session: "price"}
	point := "SubagentStart"
	if mode == "end" {
		point = "SubagentStop"
	}
	d.add("owner", "确定这一次激活", "runInfo", "func (visit *WorkerVisit) OnLifecycle", "同一会话名可以被多次使用。回调绑定当前这一代实例。", "price · 第一次打开")
	deliver := old.OnLifecycle(point)
	d.add("match", "选择检查点", "subagentPayload", "return func(texts", "通用匹配对象是 general-purpose。检查命令收到的是孩子的标识。", point)
	target := old
	if mode == "late" {
		old.End()
		target = &learn.WorkerVisit{Session: "price"}
		d.add("close", "再次打开同名孩子", "SubagentStart", "visit.closed = true", "旧回调仍持有第一次打开的对象，不能按名字重新查找并投递。", "price · 第二次打开")
	}
	accepted := deliver([]string{"核验单价"})
	n := len(target.Claim())
	value := fmt.Sprintf("已拒绝 · 新会话 %d 条", n)
	key, anchor, note := "inject", "if visit.closed", "在写入前检验这一次运行是否还在。"
	if accepted {
		value = fmt.Sprintf("孩子收到 %d 条 · 父级 0 条", n)
		anchor = "visit.pending = append"
		note = "只加入孩子的队列，不能替父级发起一次请求。"
	}
	if point == "SubagentStop" {
		key, anchor, note = "SubagentStop", "if point !=", "结束钩子可以观察结果。它的输出不会再次唤醒孩子。"
		value = fmt.Sprintf("仅观察 · 新增 %d 条", n)
	}
	d.add("input", "核对收到消息的人", key, anchor, note, value)
}
