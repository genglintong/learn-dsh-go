package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) jobExample(mode string) error {
	modes := map[string][]string{
		"jobslot":   {"full", "direct", "peer", "track", "offline"},
		"handoff":   {"move", "stop", "cancel", "exited"},
		"jobtail":   {"batch", "once", "rune", "fit"},
		"jobcursor": {"repeat", "first", "done", "steer"},
		"jobnotice": {"wait", "wake", "over", "short", "quiet"},
		"jobreopen": {"logged", "start", "finish", "pending"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown job mode")
	}
	switch d.Sample {
	case "jobslot":
		d.jobslotExample(mode)
	case "handoff":
		d.handoffExample(mode)
	case "jobtail":
		d.jobtailExample(mode)
	case "jobcursor":
		d.jobcursorExample(mode)
	case "jobnotice":
		d.jobnoticeExample(mode)
	case "jobreopen":
		d.jobreopenExample(mode)
	}
	return nil
}

func (d *example) jobslotExample(mode string) {
	owner := "desk"
	if mode == "peer" {
		owner = "other"
	}
	bg, ctl := mode != "direct" && mode != "track", mode != "offline"
	seats := []learn.JobSeat{{Owner: "desk", State: "stopping"}, {Owner: "other", State: "completed"}}
	limit := 1
	if mode == "track" {
		limit = 2
	}
	d.Input = fmt.Sprintf("%s · 后台 %t · 上限 %d · 控制器 %t", owner, bg, limit, ctl)
	d.add("count", "找到当前会话", "activeJobCount", "s.Owner == owner", "desk 有一条还在停止的命令，other 只留了一条结束记录。谁还占着位置？", "desk 占 1 个 · other 占 0 个")
	d.add("intent", "分开两种请求", "JOB_CONTROLLER_UNAVAILABLE", "if background", "只有明确要求脱离前台时，缺控制器才会让启动本身失败。普通命令还有直接执行的机会。", fmt.Sprintf("必须拿到后台编号 %t", bg))
	route := learn.ChooseJob(seats, owner, limit, bg, ctl, true)
	d.add("admit", "选择启动路径", "startJob", "return \""+route+"\"", "把可否执行与可否转后台拆开。direct 仍会启动，full 和 no-controller 都不会产生进程。", route)
}

func (d *example) handoffExample(mode string) {
	live, tracked := mode != "exited", mode != "stop"
	cause := "timeout"
	if mode == "cancel" {
		cause = "cancel"
	}
	d.Input = fmt.Sprintf("p7 · %s · 运行 %t · 已登记 %t", cause, live, tracked)
	d.add("state", "重新查一次终态", "waitOnJob", "if !running", "计时器和退出通知可能同时就绪。重新查看进程，已退出时只需收结果。", fmt.Sprintf("仍在运行 %t", live))
	d.add("reason", "解释为什么返回", "killJob", "if why == \"cancel\"", "取消会收回所有权并请求停止。普通到期则要先判断是否已有服务接管进程。", cause)
	action, id := learn.CommandEnd("p7", cause, live, tracked)
	if id == "" {
		id = "无编号"
	}
	d.add("return", "检查交出去的编号", "promoted", "return \""+action+"\"", "只有移交使用原编号 p7。重新启动一次会让计数文件多出一笔，即使命令内容完全相同。", action+" · "+id)
}

func (d *example) jobtailExample(mode string) {
	parts := map[string][]string{"batch": {"0123456789", "ABCDEF"}, "once": {"0123456789ABCDEF"}, "rune": {"123456789甲乙丙"}, "fit": {"甲乙"}}[mode]
	limit := 8
	if mode == "fit" {
		limit = 6
	}
	d.Input = fmt.Sprintf("%q · 预算 %d 字节", parts, limit)
	whole := strings.Join(parts, "")
	d.add("pull", "辨认采样边界", "startPump", "size += len(s)", "一次采样可能收走多次写入。先看总字节数，再标出轮询真正分开的批次。", fmt.Sprintf("%d 批 · %d 字节", len(parts), len(whole)))
	left := slices.Clone(parts)
	for len(left) > 1 && len(strings.Join(left, "")) > limit {
		left = left[1:]
	}
	d.add("evict", "先移除完整旧块", "trim", "for len(chunks) > 1", "只要还有多批，超额就从最旧的一批开始移除。缺少的内容不会再从旧批里补回。", fmt.Sprintf("剩余 %q", left))
	kept, lost := learn.KeepOutput(parts, limit)
	anchor := "return chunks, false"
	if lost {
		anchor = "return chunks, true"
		if len(parts) == 1 {
			anchor = "!utf8.RuneStart(tail[0])"
		}
	}
	d.add("tail", "保护最后一个汉字", "utf8Tail", anchor, "单独一块仍然超限，才把起点移到合法的字符边界。因此可能有剩余预算。", fmt.Sprintf("%s · 丢失 %t", strings.Join(kept, ""), lost))
}

func (d *example) jobcursorExample(mode string) {
	feed := []learn.JobPiece{{Text: "price"}}
	status := "running"
	after := 0
	if mode != "first" {
		_, after = learn.ReadDelta(feed, 0, status)
	}
	if mode == "done" {
		feed = append(feed, learn.JobPiece{Err: true, Text: "fee"}, learn.JobPiece{Text: "end\n"})
		status = "completed, exit code: 3"
	}
	if mode == "steer" {
		status = "running, user steered"
	}
	d.Input = fmt.Sprintf("%d 块 · 已读 %d · %s", len(feed), after, status)
	d.add("cursor", "从上次交付点开始", "readJob", "range pieces[after:]", "列表只看状态，不移动位置。模型主动读才跨过刚交出去的内容。", fmt.Sprintf("新增 %d 块", len(feed)-after))
	text, next := learn.ReadDelta(feed, after, status)
	d.add("group", "按通道拼接", "readBody", "if err.Len() > 0", "标准输出排在前面，错误输出另起一段。跨通道的书写次序不能从这里还原。", fmt.Sprintf("读取位置 %d → %d", after, next))
	ref := "readBody"
	if mode == "steer" {
		ref = "user steered"
	}
	d.add("status", "状态独立更新", ref, "addLine(\"[status: \"", "即使一次没有新字节，也要交代当前进程是否仍在运行。用户插话仅仅结束等待。", strings.ReplaceAll(text, "\n", " · "))
}

func (d *example) jobnoticeExample(mode string) {
	note := "p7 已结束，输出 price"
	c := learn.Completion{Waiting: mode == "wait", Quiet: mode == "quiet", Notice: note, InlineBytes: len(note), Limit: 1, Idle: true}
	if mode == "short" {
		c.InlineBytes--
	}
	if mode == "over" {
		c.Spent = 1
	}
	d.Input = fmt.Sprintf("等待 %t · 安静 %t · 已用 %d/1", c.Waiting, c.Quiet, c.Spent)
	d.add("observer", "谁在领取", "awaited", "if c.KilledByTool || c.Waiting", "结算当时有人等待，等待工具的返回就能带走结果。此时没有第二条通知需要投递。", fmt.Sprintf("等待者 %t", c.Waiting))
	route, inline := learn.RouteCompletion(c)
	if c.Waiting {
		d.add("skip", "跳过通知", "awaited", "return \"result\", false", "这一分支根本不用计算通知长度。读者直接从工具结果获得本次未读内容。", "无需组装")
	} else {
		d.add("bytes", "算上标题与状态", "inlineCompletionNotice", "len(c.Notice) <= c.InlineBytes", "即使 price 只有五个字节，标题和状态也占用通知的额度。差一个字节也只能发取回提示。", fmt.Sprintf("需要 %d · 上限 %d", len(note), c.InlineBytes))
	}
	at := "return \"" + route + "\""
	d.add("wake", "决定什么时候送到", "spentWakes", at, "唤醒会多开一次模型回合。预算不足或安静模式仍可把消息留到下一步，由后续输入带走。", fmt.Sprintf("%s · 直送 %t", route, inline))
}

func (d *example) jobreopenExample(mode string) {
	facts := []learn.JobFact{{Kind: "job/registered", ID: "p7"}, {Kind: "job/settled", ID: "p7"}, {Kind: "agent/inbox/spliced", ID: "n1", Text: "price"}, {Kind: "user/message", ID: "n1", Text: "price"}}
	facts = facts[:map[string]int{"logged": 4, "start": 1, "finish": 2, "pending": 3}[mode]]
	d.Input = "进程重启 · 最后事件 " + facts[len(facts)-1].Kind
	d.add("journal", "重放作业历史", "recordSessionEvent", "for _, e := range log", "改变断点，再检查生命周期记录、通知入队和正文入账是不是同时发生的。", fmt.Sprintf("读入 %d 条记录", len(facts)))
	history, live := learn.ReopenJobs(facts)
	d.add("history", "只取已交付正文", "user/message", "e.Kind != \"user/message\"", "等到 user/message 真正写到日志，再把消息放进历史。只入队时仍有被撤回的可能。", fmt.Sprintf("已交付 %d 条", len(history)))
	d.add("lookup", "检查新进程的登记表", "store", "return history, false", "历史可由磁盘重建，操作系统句柄跟随原进程。新的服务从空表启动，不能凭旧编号发停止信号。", fmt.Sprintf("历史 %v · 可控制 %t", history, live))
}
