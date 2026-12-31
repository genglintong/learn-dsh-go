package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) projectionExample(mode string) error {
	modes := map[string][]string{
		"rowstamp":     {"blank", "missing", "negative"},
		"sameborn":     {"same", "reset", "side", "move"},
		"publiccut":    {"both", "price", "none"},
		"oldcaption":   {"older", "current", "future", "foreign"},
		"overlap":      {"ready", "changed", "empty"},
		"rowresume":    {"normal", "gap", "future"},
		"poisonrow":    {"clean", "title", "price"},
		"lastseed":     {"nested", "resume", "one"},
		"resumemark":   {"first", "again", "repair"},
		"retrybill":    {"replace", "retry", "later"},
		"sectionstate": {"change", "retire", "reset"},
		"cacheclock":   {"wait", "limit", "end", "late"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown projection mode")
	}
	switch d.Sample {
	case "rowstamp":
		d.rowstampExample(mode)
	case "sameborn":
		d.samebornExample(mode)
	case "publiccut":
		d.publiccutExample(mode)
	case "oldcaption":
		d.oldcaptionExample(mode)
	case "overlap":
		d.overlapExample(mode)
	case "rowresume":
		d.rowresumeExample(mode)
	case "poisonrow":
		d.poisonrowExample(mode)
	case "lastseed":
		d.lastseedExample(mode)
	case "resumemark":
		d.resumemarkExample(mode)
	case "retrybill":
		d.retrybillExample(mode)
	case "sectionstate":
		d.sectionstateExample(mode)
	case "cacheclock":
		d.cacheclockExample(mode)
	}
	return nil
}

func (d *example) rowstampExample(mode string) {
	seq := -1
	if mode == "negative" {
		seq = -2
	}
	present := mode != "missing"
	d.Input = fmt.Sprintf("标题版本 1，序号 %d，含值字段 %t", seq, present)
	value := "val = null"
	if !present {
		value = "缺少 val"
	}
	result := "拒绝记录"
	if learn.HasCheckpointCell(1, seq, present) {
		result = "可保存"
	}
	d.add("stamp", "先记下观察位置", "checkpoint", "func HasCheckpointCell", "初次建立缓存时可能还没有观察到第一条事件。用负一表示这个早于零的位置。", fmt.Sprintf("seq = %d", seq))
	d.add("presence", "再看值是否存在", "checkpointRow", "version < 0", "允许标题暂时为空，不能让写入方省掉值字段。还要防止出现比负一更早的位置。", value)
	d.add("persist", "交给存储域", "projectionCacheDomainSpec", "return hasValue", "通过行检查才有资格组成会话记录。域的版本用来识别外层文件结构。", result)
}

func (d *example) samebornExample(mode string) {
	a := learn.LogBirth{Created: 23, Directory: "basket"}
	b := a
	switch mode {
	case "reset":
		b.Created++
	case "side":
		b.Seeded = true
	case "move":
		b.Directory = "market"
	}
	d.Input = fmt.Sprintf("相同名称，旧头 %v，新头 %v", a, b)
	result := "来源不同"
	if learn.SameGeneration(a, b) {
		result = "来源一致"
	}
	d.add("born", "比创建时刻", "checkpointIdentity", "left.Created", "名字可以复用。先找一次删除再创建能够改变的头字段，比如创建时刻。", fmt.Sprintf("%d 和 %d", a.Created, b.Created))
	d.add("directory", "比起点", "lifecycleIdentityOf", "left.Directory", "会话内可以切目录，这里使用头上记下的出发点，不能用结束时停留的位置。", a.Directory+" 和 "+b.Directory)
	d.add("branch", "再比是否继承", "lifecycleIdentityMatches", "left.Seeded", "比较分支身份后才能确定来源。精确恢复还需要格式版本与继承事件数。", result)
}

func (d *example) publiccutExample(mode string) {
	title := mode == "both"
	price := mode != "none"
	cells := []learn.ListingCell{{Seq: 0, Public: title, Valid: true}, {Seq: 1, Public: price, Valid: true}, {Seq: -1, Valid: true}}
	d.Input = "标题到 0，金额到 1，内部计数到 -1"
	n, ok := learn.VisibleCut(cells)
	out := "不返回快照"
	if ok {
		out = fmt.Sprintf("共同读到 %d", n)
	}
	d.add("choose", "选择要显示的列", "cachedSnapshot", "func VisibleCut", "只展示金额时，无需等待标题跟上。这里把选择结果和有没有公开视图合在一起。", fmt.Sprintf("标题 %t，金额 %t", title, price))
	d.add("filter", "过滤内部单元", "viewCheckpoint", "!row.Public", "内部计数虽然也在同一份文件里，却没有公开视图。它不影响这一次列表进度。", fmt.Sprintf("内部计数可见 %t", cells[2].Public))
	d.add("minimum", "找共同进度", "viewRecord", "row.Seq < low", "对实际展示的行求最小位置。没有行通过校验时，应明确告诉上层此次未命中。", out)
}

func (d *example) oldcaptionExample(mode string) {
	old := map[string]int{"older": 3, "current": 4, "future": 5, "foreign": 3}[mode]
	same := mode != "foreign"
	d.Input = fmt.Sprintf("旧格式 %d，当前 4，来源一致 %t", old, same)
	out := "不走回退"
	if learn.AllowFormerTitle(same, old, 4) {
		out = "只借标题"
	}
	d.add("purpose", "限定目标", "cachedPredecessorTitle", "func AllowFormerTitle", "旧的展示标题对用户仍有帮助。队列、权限、用量等会影响后续执行的状态不在这个入口。", "允许查询的键只有 title")
	d.add("former", "检查是否前代", "predecessorIdentityMatches", "if !same", "先认来源，再比较代次。这里的格式指日志版本，别拿标题行自己的算法版本来比。", fmt.Sprintf("同源 %t，旧版更小 %t", same, old < 4))
	d.add("route", "选择查询路径", "currentLifecycleMatches", "old < current", "同代可以尝试正常列表。更早一代才有资格走前代标题路径，未来格式两者都不满足。", out)
}

func (d *example) overlapExample(mode string) {
	cells := []learn.RestartCell{{Seq: 5, Compatible: true}, {Seq: 2, Compatible: mode != "changed"}, {Seq: 4, Compatible: true}}
	if mode == "empty" {
		cells = nil
	}
	d.Input = fmt.Sprintf("各单元的末尾和版本是否可用 %v", cells)
	start, read := learn.FirstLogRead(cells)
	out := "无需读"
	if read {
		out = fmt.Sprintf("从 %d 读", start)
	}
	d.add("need", "找最早需要的事件", "restoreFloor", "!row.Compatible", "各行下一条分别是它们已读位置加一。某个版本变动会让那一行需要从头开始。", fmt.Sprintf("生效单元 %d 个", len(cells)))
	d.add("cursor", "确认是否有上一个位置", "cursorBefore", "start = min", "有生效单元才需要起点。如果最早一行尚未消费任何事件，日志要从零开始。", fmt.Sprintf("需要事件 %t", read))
	d.add("anchor", "向前多取一条", "restore", "return max(0, start)", "保留与上次位置重叠的一条，用它区别没有新事件和文件已经变短。应用时还要跳过它。", out)
}

func (d *example) rowresumeExample(mode string) {
	saved, seen, base := 7, 1, 1
	amounts := []int{7, 1, 0}
	switch mode {
	case "gap":
		base = 3
		amounts = []int{0}
	case "future":
		saved = 99
		seen = 9
		base = 0
		amounts = []int{0, 7, 1, 0}
	}
	d.Input = fmt.Sprintf("已到 %d，金额 %d，从 %d 读到 %v", seen, saved, base, amounts)
	n, ok := learn.Reprice(saved, seen, base, amounts)
	out := "需要完整日志"
	if ok {
		out = fmt.Sprintf("金额 %d", n)
	}
	d.add("offset", "换算切片下标", "restore", "next := seen + 1 - base", "事件用全局序号，切片下标从零开始。下一条减去切片起点，得到准备应用的位置。", fmt.Sprintf("%d + 1 - %d = %d", seen, base, seen+1-base))
	d.add("gap", "判断覆盖是否连续", "identityMatches", "if base != 0", "先假设会话身份已经核对。下标不在可用范围时，只有从零读取的完整输入能自行补救。", fmt.Sprintf("握有完整日志 %t", base == 0))
	d.add("advance", "只加后面的变化", "coldSnapshot", "range amounts[next:]", "同一条可以多读一次，不能再加一次。只有确认所有变更都已覆盖才交出新读数。", out)
}

func (d *example) poisonrowExample(mode string) {
	okTitle, okPrice := mode != "title", mode != "price"
	cache := learn.BasketView{Title: "checkout", Amount: 100}
	d.Input = fmt.Sprintf("候选 100，标题正常 %t，金额正常 %t", okTitle, okPrice)
	result := learn.RepairPair(cache, okTitle, okPrice, "checkout", []int{7, 1})
	d.add("shape", "逐项检查内部类型", "stateSchema", "func RepairPair", "合法的外壳仍可能包着错误的内容。这里用两个布尔值保留单元校验器的判断。", fmt.Sprintf("标题 %t，金额 %t", okTitle, okPrice))
	d.add("fallback", "整组采用或整组重放", "hydratePrepared", "titleOK && priceOK", "会话准备时有完整事件。首次恢复失败，拿空的检查点再尝试整组恢复。", fmt.Sprintf("使用候选 %t", okTitle && okPrice))
	d.add("replace", "发布相同末尾的状态", "hydrate", "fresh.Amount += n", "不同测试数据故意让缓存和日志算出不同金额，借此辨认选择了哪条执行路径。", fmt.Sprintf("金额 %d", result.Amount))
}

func (d *example) lastseedExample(mode string) {
	events := map[string][]string{"nested": {"item", "inherited", "resume", "sale", "inherited", "resume"}, "resume": {"item", "resume"}, "one": {"item", "inherited", "resume"}}[mode]
	d.Input = strings.Join(events, " → ")
	marks := []string{}
	for i, e := range events {
		if e == "inherited" {
			marks = append(marks, fmt.Sprint(i))
		}
	}
	n := learn.BranchCut(events)
	d.add("flag", "圈出继承标记", "needsInheritedSeedMarker", "kind == \"inherited\"", "普通重开和分支有相同的事件名称。先看数据里是否明确携带了继承标志。", fmt.Sprintf("带继承标志的位置 %v", marks))
	d.add("last", "保留最后一次", "lastInheritedMarker", "cut = seq", "分支的历史里可能带有祖先的分界。从前往后遍历，每遇到一条新标记都要更新。", fmt.Sprintf("本代切点 %d", n))
	d.add("identify", "检查继承长度", "identityOf", "return cut", "这里的序号从零开始，位于第四号位置的标记前恰有四条记录，不包括标记本身。", fmt.Sprintf("继承 %d 条", n))
}

func (d *example) resumemarkExample(mode string) {
	last, repairs := 12, 0
	if mode == "again" {
		last = 13
	}
	if mode == "repair" {
		repairs = 2
	}
	ends := mode != "first"
	d.Input = fmt.Sprintf("上次停在 %d，结尾有标记 %t，修复 %d 条", last, ends, repairs)
	n := learn.CreatedThrough(last, repairs, ends)
	d.add("fix", "先算修复后的位置", "firstLiveSeq", "after := last + repairs", "本例只看普通重开。有修复时，旧文件最后的标记已经不能代表新补进去的事件。", fmt.Sprintf("修复后到 %d", last+repairs))
	d.add("ready", "补齐恢复分界", "announce", "repairs > 0", "没有修复且最后一条已经是标记时就沿用原尾。其他情形需要一次新的结束标记。", fmt.Sprintf("新标记 %d 条", n-last-repairs))
	d.add("create", "此时才允许观察创建", "session/created", "return after", "即使没有下一轮提问，观察创建的监听器也该看到这条已提交的标记。", fmt.Sprintf("创建时到 %d", n))
}

func (d *example) retrybillExample(mode string) {
	same, retried := mode != "later", mode == "retry"
	d.Input = "累计输入 17，上次计 7，本次上报 8"
	n := learn.AccountSettlement(17, 7, 8, same, retried)
	d.add("before", "找回上次结算", "tokenUsageStateSchema", "func AccountSettlement", "对外查询只需累计值，恢复时还要知道最后一次来自哪一回合、哪一步和多少用量。", "上一次 7，历史其余 10")
	d.add("attempt", "还属于同一次尝试吗", "tokenUsageProjectionDefinition", "sameStep && !retried", "同一步也可能重新尝试。重试标记切断替换关系，已经发生的消耗都留在总账。", fmt.Sprintf("同一步 %t，已重试 %t", same, retried))
	d.add("bill", "扣旧值再加新值", "addReplacing", "return total + current", "把本次输入加到扣除可替换项后的总量上。实际实现对四个用量桶分别执行。", fmt.Sprintf("总量 %d", n))
}

func (d *example) sectionstateExample(mode string) {
	before := []learn.PromptPiece{{Name: "price", Text: "7"}, {Name: "tax", Text: "1"}}
	piece := learn.PromptPiece{Name: "price", Text: "8"}
	d.Input = "原有 price=7，tax=1"
	next := learn.SectionUpdate(before, piece, mode == "reset", mode == "retire")
	items := []string{}
	for _, p := range next {
		items = append(items, p.Name+"="+p.Text)
	}
	text := piece.Text
	if mode == "retire" {
		text = "无须正文"
	}
	d.add("content", "根据说明取正文", "textAt", "func SectionUpdate", "一条消息可以有多个正文块，先按下标找到本段文本。撤下时只需要知道名称。", text)
	d.add("reset", "决定是否保留现有段", "apply", "if !reset", "完整重建从空表开始。仅更新一个名称时，其他段要保留并维持已有位置。", fmt.Sprintf("保留旧表 %t", mode != "reset"))
	d.add("pieces", "保存内部提示", "sectionAdmissionsDefinition", "out[i] = piece", "对同名段进行替换或撤下。最后的段表用于构造下一次请求，不需要显示到会话列表。", strings.Join(items, "，"))
}

func (d *example) cacheclockExample(mode string) {
	now, count := 14, 2
	if mode == "limit" {
		count = 3
	}
	if mode == "late" {
		now = 17
	}
	end := mode == "end"
	d.Input = fmt.Sprintf("首条在 10 秒，当前 %d 秒，已有 %d 条，回合结束 %t", now, count, end)
	n := learn.NextFlush(10, now, 5, count, 3, end)
	d.add("trigger", "检查是否提前触发", "installWritePath", "turnEnd || count >= limit", "先看回合有没有结束，或者待写事件够不够多。这两种情形都不必等定时器。", fmt.Sprintf("现在触发 %t", end || count >= 3))
	d.add("deadline", "首次变更才开始计时", "markClean", "deadline := first + interval", "后到的事件共用原定时器。写完后清掉上一次的计数和定时器，才能开始下一批。", "原定 10 + 5 = 15 秒")
	d.add("commit", "以已提交的日志为准", "write", "return max(now, deadline)", "示例假设日志已落盘，因而触发即可写。实际还需等日志刷新，定时器回调也可能晚到。", fmt.Sprintf("日志需在第 %d 秒那次尝试前提交", n))
	d.add("soft", "把失败留在缓存层", "flushSoft", "func NextFlush", "缓存写入失败仍能从日志重建。这里给出预计尝试写入的时点，无法保证介质已经写好。", fmt.Sprintf("%d 秒写入", n))
}
