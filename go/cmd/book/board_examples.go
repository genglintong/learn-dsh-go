package main

import (
	"errors"
	"fmt"
	"slices"

	"dsh-lesson/learn"
)

func (d *example) boardExample(mode string) error {
	modes := map[string][]string{
		"teamflag": {"fresh", "resume", "off", "seed", "legacy"},
		"claim":    {"race", "reread", "blocked", "single"},
		"blockers": {"cycle", "diamond", "self", "clear"},
		"scopes":   {"parent", "prefix", "reverse", "done"},
		"taskpage": {"first", "second", "exact", "past"},
		"shared":   {"first", "lost", "down"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown board mode")
	}
	switch d.Sample {
	case "teamflag":
		d.teamflagExample(mode)
	case "claim":
		d.claimExample(mode)
	case "blockers":
		d.blockersExample(mode)
	case "scopes":
		d.scopesExample(mode)
	case "taskpage":
		d.taskpageExample(mode)
	case "shared":
		d.sharedExample(mode)
	}
	return nil
}

func (d *example) teamflagExample(mode string) {
	var facts []learn.BoardFact
	prefix := 0
	startup, defaultOn := mode != "resume", true
	switch mode {
	case "off":
		facts = []learn.BoardFact{{Mode: "off"}, {TaskRoot: "desk"}}
	case "seed":
		facts = []learn.BoardFact{{Mode: "on"}}
		prefix, defaultOn = 1, false
	case "legacy":
		facts = []learn.BoardFact{{TaskRoot: "desk"}}
		defaultOn = false
	}
	d.Input = fmt.Sprintf("desk · 启动 %t · 默认启用 %t · 继承 %d 条", startup, defaultOn, prefix)
	d.add("seed", "划开继承的历史", "inheritedEventCount", "if index < inherited", "历史可以帮助模型理解当前讨论。先找到本团队可以用来决定模式的起点。", fmt.Sprintf("本地记录 %d 条", len(facts)-prefix))
	enabled, save := learn.BoardChoice("desk", facts, prefix, startup, defaultOn)
	prior, _ := learn.BoardChoice("desk", facts, prefix, false, false)
	d.add("select", "重放已有决定", "applyTask", "switch fact.Mode", "明确关闭也算有过选择。只有尚未选择时，当前团队的旧任务才会让开关自动打开。", fmt.Sprintf("应用默认值前 · 启用 %t", prior))
	at := "return enabled, false"
	if save {
		at = "return true, true"
	}
	d.add("mode", "是否需要写一条决定", "defaultEnabled", at, "恢复时不能因为系统现在的默认值发生变化就补开任务板。只有新建且没有旧决定才检查默认值。", fmt.Sprintf("开启 %t · 写入 %t", enabled, save))
}

func (d *example) claimExample(mode string) {
	t := learn.Ticket{Revision: 1, State: "pending", Blocked: mode == "blocked"}
	d.Input = fmt.Sprintf("task-1 · v1 · pending · 受阻 %t", t.Blocked)
	d.add("base", "记住准备修改的版本", "expectedRevision", "if expected != current.Revision", "先把看到的版本装进请求。后台的任务可能在请求到达之前已经换了负责人。", "price 读到 v1")
	first, code := learn.ClaimTicket(t, 1, "price")
	at := "current.Owner, current.State"
	if first.Blocked {
		at = `return current, "BLOCKED"`
	}
	d.add("first", "第一次尝试认领", "taskReady", at, "对照版本后，还得看它是不是空闲的待办，依赖能否允许现在开始。", fmt.Sprintf("price → %s · v%d", code, first.Revision))
	next := first
	ref, label, note := "taskReady", "看第一份回执", "没有其他请求时，仍要核对拒绝是否让版本号增加。失败应留下原状。"
	if mode == "race" || mode == "reread" {
		expect := 1
		at, ref, label, note = `return current, "STALE"`, "expectedRevision", "第二个请求还带着旧版本", "两人都读到第一版。版本先于归属检查，所以这里看到过期，尚未判断能不能抢走这张卡。"
		if mode == "reread" {
			expect = 2
			at, ref, label, note = `return current, "OWNED"`, "claim", "第二个请求已经重读", "知道最新版本只能证明你见过现状。另一个人已经拥有它，仍不能靠重新认领来改派。"
		}
		next, code = learn.ClaimTicket(first, expect, "stock")
	}
	owner := next.Owner
	if owner == "" {
		owner = "无人"
	}
	d.add("result", label, ref, at, note, fmt.Sprintf("%s · v%d · %s", code, next.Revision, owner))
}

func (d *example) blockersExample(mode string) {
	graph := map[string][]string{"A": {}, "B": {"A"}, "C": {"B"}, "D": {"A"}}
	id, proposed := "A", []string{"C"}
	switch mode {
	case "diamond":
		id, proposed = "C", []string{"B", "D"}
	case "self":
		proposed = []string{"A"}
	case "clear":
		id, proposed = "C", nil
	}
	d.Input = fmt.Sprintf("C 等 B · B 和 D 等 A · 改为 %s 等 %v", id, proposed)
	d.add("edit", "只替换一张卡的等待列表", "dependencies", "for _, dep := range proposed", "给节点画出指向前置任务的箭头。去掉旧箭头之后，新列表为空就没有新环。", fmt.Sprintf("%s → %v", id, proposed))
	cycle := learn.BlockerLoop(graph, id, proposed)
	d.add("walk", "沿着箭头走", "visiting", "if node == id", "这里的旧图已经通过检查，任何新环都要回到当前节点。两条路径穿过同一个点还不足以定罪。", fmt.Sprintf("回到 %s = %t", id, cycle))
	at, result := "return false", "允许 · 没有回路"
	if cycle {
		at, result = "if reaches(dep)", "拒绝 · 存在回路"
	}
	d.add("candidate", "只对候选图下结论", "assertTaskGraphCandidate", at, "练习只判断环。实际实现还会拒绝悬空引用，所有检查通过才写回新的任务。", result)
}

func (d *example) scopesExample(mode string) {
	self := learn.WorkArea{ID: "B", Status: "pending", Paths: []string{"lib/price.go"}}
	writer := learn.WorkArea{ID: "A", Status: "in_progress", Paths: []string{"lib", "lib/price.go"}}
	switch mode {
	case "prefix":
		self.Paths = []string{"library"}
	case "reverse":
		self.Paths, writer.Paths = []string{"lib"}, []string{"lib/price.go"}
	case "done":
		writer.Status = "completed"
	}
	d.Input = fmt.Sprintf("B 写 %v · A 写 %v · A %s", self.Paths, writer.Paths, writer.Status)
	d.add("activity", "先找活跃的写入者", "projectTaskView", "if other.ID == self.ID", "自己与自己重合没有意义。已经交付的任务也不再是正在写入的成员。", "A · "+writer.Status)
	risks := learn.RiskyWriters(self, []learn.WorkArea{self, writer})
	d.add("segments", "比较路径段", "scopesOverlap", "if a == b", "两个方向都要试，父目录名的下一个字符必须是斜杠。前缀相同的两个不同目录可以各写各的。", fmt.Sprintf("需要提醒 %d 个任务", len(risks)))
	d.add("conflict", "一次提醒对应一张卡", "writeScopeWarnings", "return names", "循环按任务去重。提醒描述的是此刻能看到的风险，能否写文件仍由权限和版本检查决定。", fmt.Sprintf("提醒 %v", risks))
}

func (d *example) taskpageExample(mode string) {
	rows := []learn.Ticket{{State: "in_progress"}, {State: "pending"}, {State: "deleted"}, {State: "pending"}, {State: "pending", Blocked: true}, {State: "pending"}}
	cursor, limit := 0, 2
	switch mode {
	case "second":
		cursor = 2
	case "exact":
		limit = 3
	case "past":
		cursor = 9
	}
	d.Input = fmt.Sprintf("只选 ready · 跳过 %d 条 · 每页 %d 条", cursor, limit)
	all, _ := learn.ReadyPage(rows, 0, len(rows))
	d.add("filter", "先划掉不符合的行", "list", `if row.State != "pending"`, "在原表上编号，划掉进行中、已删除和条件未满足的任务。剩下的才有资格参与计数。", fmt.Sprintf("候选 %v", all))
	d.add("skip", "在候选行中跳过已读部分", "unowned", "if matched < cursor", "这里按已匹配行数计数，直接跳过原表里的两行会在第二页再读到一次第四张卡。", fmt.Sprintf("跳过 %d 条候选", cursor))
	page, next := learn.ReadyPage(rows, cursor, limit)
	at := "return indices, 0"
	if next != 0 {
		at = "return indices, matched"
	}
	d.add("cursor", "有没有下一条", "nextCursor", at, "恰好占满一页时，还得确认后面有没有符合的任务。练习的零表示结束，工具响应会省略字段。", fmt.Sprintf("显示 %v · 下页 %d", page, next))
}

func (d *example) sharedExample(mode string) {
	calls := 0
	desk := learn.SharedDesk{Current: learn.Ticket{Revision: 1, State: "pending"}, Store: func(learn.Ticket) error {
		calls++
		if mode == "down" || mode == "lost" && calls == 1 {
			return errors.New("write failed")
		}
		return nil
	}}
	d.Input = "price 和 stock 都在 v1 提出认领，按这个顺序入锁"
	d.add("lock", "共用根会话的锁", "transact", "d.mu.Lock()", "两人使用同一个任务板指针。这里固定进入顺序，测试会用两个并发调用再试一次。", "price 先进入")
	a := desk.Take("price", 1)
	d.add("append", "第一份修改能发布吗", "appendAndFlush", "if err := d.Store", "练习中的写入失败发生在保存之前。先看保存结果，才能知道下一位会读到几号版本。", fmt.Sprintf("%s · v%d", a, desk.Current.Revision))
	b := desk.Take("stock", 1)
	d.add("publish", "在锁内再读一次", "rootOf", "ClaimTicket(d.Current", "第二个人必须在同一根下重新检查版本。第一次确实没写进去时，第二个人的第一版仍然有效。", fmt.Sprintf("%s → %s · v%d · %d 次写入", a, b, desk.Current.Revision, calls))
}
