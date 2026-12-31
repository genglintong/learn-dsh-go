package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) queryExample(mode string) error {
	modes := map[string][]string{
		"twosources":   {"both", "clash", "disk"},
		"readtail":     {"started", "declared", "active"},
		"familytrace":  {"normal", "absent", "loop"},
		"surfaceorder": {"visible", "reverse", "skip"},
		"causechain":   {"early", "summary", "untouched"},
		"extracttext":  {"body", "call", "none"},
		"querycost":    {"all", "within", "large", "edge"},
		"mirrorindex":  {"live", "change", "same", "gone"},
		"hitwindow":    {"middle", "tail", "two"},
		"bestmatch":    {"all", "now", "tie"},
		"pagebound":    {"other", "edit", "wrong"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown query mode")
	}
	switch d.Sample {
	case "twosources":
		d.twosourcesExample(mode)
	case "readtail":
		d.readtailExample(mode)
	case "familytrace":
		d.familytraceExample(mode)
	case "surfaceorder":
		d.surfaceorderExample(mode)
	case "causechain":
		d.causechainExample(mode)
	case "extracttext":
		d.extracttextExample(mode)
	case "querycost":
		d.querycostExample(mode)
	case "mirrorindex":
		d.mirrorindexExample(mode)
	case "hitwindow":
		d.hitwindowExample(mode)
	case "bestmatch":
		d.bestmatchExample(mode)
	case "pagebound":
		d.pageboundExample(mode)
	}
	return nil
}

func (d *example) twosourcesExample(mode string) {
	disk := &learn.Observation{ID: "alpha", Created: 10}
	current := *disk
	var live = &current
	if mode == "clash" {
		live.Created = 11
	}
	if mode == "disk" {
		live = nil
	}
	d.Input = fmt.Sprintf("磁盘 alpha · 创建时刻 10 · 在线 %v", live)
	chosen, persisted := learn.PreferObservation(live, disk)
	d.add("list", "先读磁盘目录", "listSessions", "if disk != nil", "磁盘只有一行，暂时挂在 alpha 这个标识下。此时还没有决定谁提供正文。", "alpha · disk")
	d.add("same", "检查两个来源能否合并", "assertSessionHeadersCompatible", "*live != *disk", "目录需要同时说明两个来源。两边都有同名记录时，先核对创建时间等不可变事实。", fmt.Sprintf("在线 %v · 磁盘 %v", live, disk))
	d.add("pick", "选择这一行的正文", "load", "return \"live\", disk != nil", "身份一致时优先取在线内容，磁盘仍算存在。冲突结果没有一行可以交付。单独按标识读取在线内容可直接返回。", fmt.Sprintf("%s · 磁盘 %t", chosen, persisted))
}

func (d *example) readtailExample(mode string) {
	b := learn.ReadBoundary{Live: mode == "active", Turn: true, Step: true, PendingCalls: []bool{mode != "declared"}}
	d.Input = fmt.Sprintf("回合 1 · 步骤 1 · 已启动 %t · 在线 %t", b.PendingCalls[0], b.Live)
	suffix := learn.ClosingEvents(b)
	d.add("prefix", "只读打开一份前缀", "readColdSessionLog", "if b.Live || !b.Turn", "磁盘上还没有结束行。在线写入者可以继续追加，只能对退出后的冷读结果补一个结尾。", fmt.Sprintf("仍在线 %t", b.Live))
	d.add("call", "声明和启动分开记", "ToolCallRecovery", "if started", "查看工具有没有被记为开始执行。没有收到结果时，启动记录决定能不能断言它还没动过外部状态。", fmt.Sprintf("开始证据 %t", b.PendingCalls[0]))
	d.add("suffix", "按依赖顺序结束", "openTurnClosers", "return append(suffix, \"turn/end\")", "缺的工具回执先补，随后才关步骤和回合。检查原文件会发现这几行只存在于返回值。", fmt.Sprint(suffix))
}

func (d *example) familytraceExample(mode string) {
	parents := map[string]string{"math": "price", "price": "lead", "lead": ""}
	if mode == "absent" {
		delete(parents, "lead")
	}
	if mode == "loop" {
		parents["lead"] = "math"
	}
	d.Input = fmt.Sprintf("从 math 开始 · %v", parents)
	path, status := learn.TraceParents(parents, "math")
	d.add("parent", "从当前会话找上一层", "traceSession", "parent, ok := parents[id]", "先用标识找父指针，math 的上一级是 price。把刚经过的标识加入访问集合。", parents["math"])
	d.add("missing", "确认上一级真的存在", "childrenByParent", "if _, ok = parents[parent]", "price 声称自己由 lead 创建。查不到 lead 时不能把 price 提升成根，已知祖先仍然有用。", fmt.Sprintf("price → %s", parents["price"]))
	d.add("seen", "不要沿着环一直走", "traceSession", "if seen[parent]", "遇到看过的会话说明谱系矛盾。完整路径和缺失路径都可以展示，出现环时放弃这条路径。", fmt.Sprintf("%v · %s", path, status))
}

func (d *example) surfaceorderExample(mode string) {
	view := []int{5, 3, 7}
	first, last := 5, 3
	sources := []int{3, 5}
	if mode == "reverse" {
		first, last = 3, 5
	}
	if mode == "skip" {
		sources = sources[1:]
	}
	d.Input = fmt.Sprintf("屏幕 %v · 目标 %d 到 %d · 引用 %v", view, first, last, sources)
	out, ok := learn.ReplaceSpan(view, first, last, 9, sources)
	d.add("span", "先找屏幕下标", "replacementRange", "lo, hi := slices.Index", "序号是物理坐标。在当前屏幕上分别找它们落到哪一格，再决定能否从左走到右。", fmt.Sprintf("左 %d · 右 %d", slices.Index(view, first), slices.Index(view, last)))
	d.add("cites", "核对被遮住的每个节点", "assertSourceEventReferences", "!slices.Contains(sources, id)", "替换会拿走区间内的所有节点。要求来源把每一条列明，后来才能追到消失的正文。", fmt.Sprintf("声明的来源 %v", sources))
	d.add("view", "保留区间之外的内容", "currentSurfaceEvents", "slices.Replace(slices.Clone", "一切通过后才生成新列表。任一检查失败都不发布新视图，原来的顺序保持不变。", fmt.Sprintf("%v · %t", out, ok))
}

func (d *example) causechainExample(mode string) {
	start := map[string]int{"early": 0, "summary": 2, "untouched": 3}[mode]
	edges := map[int]int{0: 2, 2: 5}
	d.Input = fmt.Sprintf("从第 %d 行出发 · 0 → 2 → 5", start)
	first, ok := edges[start]
	chain := learn.FollowReplacements(start, edges)
	d.add("edge", "从替换记录构造边", "analyzeEventLog", "child, ok := next[seq]", "只有真正遮住旧内容的操作才会写入下一跳。光是在来源里提到旧行，不能算一次替换。", fmt.Sprintf("存在第一跳 %t", ok))
	d.add("advance", "跟随直接替代者", "traceEvent", "seq = child", "有替换就走到新行，再从它出发查询。没有后继时立即停下，空路径也是一个正常结果。", map[bool]string{true: fmt.Sprintf("下一行 %d", first), false: "无后继"}[ok])
	d.add("chain", "核对完整路径", "derivedEventSeqs", "path = append(path, child)", "路径依次列出让内容消失的替换操作。另一个字段才记录直接引用自己的所有行。", fmt.Sprint(chain))
}

func (d *example) extracttextExample(mode string) {
	blocks := []learn.SearchBlock{{Kind: "reasoning", Body: "内部块"}}
	if mode != "none" {
		blocks = append(blocks, learn.SearchBlock{Kind: "text", Body: " apple "})
	}
	if mode == "call" {
		blocks = append(blocks, learn.SearchBlock{Kind: "tool-call", Name: "read", Body: "{}"})
	}
	d.Input = fmt.Sprintf("一条助手消息 · 共有 %d 块", len(blocks))
	text := learn.IndexWords(blocks)
	result := strings.ReplaceAll(text, "\n", " · ")
	if result == "" {
		result = "空文档"
	}
	d.add("record", "先定位事件", "buildSessionEventSearchDocuments", "for _, b := range blocks", "即使一条消息最后没有可搜索的文字，也能从原始记录找到它的类型、序号和显示状态。", "assistant/message")
	d.add("select", "按类型选正文", "extractSessionEventText", "case \"text\":", "推理与正文都可能有文本字段。只把指定块和工具调用中明确允许的字段交给索引。", fmt.Sprintf("块数 %d", len(blocks)))
	d.add("join", "检查哪些内容会被搜到", "blockText", "return strings.Join(lines", "首尾空白被修剪，工具名和参数各占一行。页面用间隔号表示换行，没有正文时跳过整份文档。", result)
}

func (d *example) querycostExample(mode string) {
	w := learn.WhereCost{Ends: 14, Within: mode == "within"}
	if mode == "large" {
		w = learn.WhereCost{Lists: []int{32755}}
	}
	if mode == "edge" {
		w = learn.WhereCost{Lists: []int{32754}}
	}
	clauses, params := w.Ends+len(w.Lists), 12+w.Ends
	for _, n := range w.Lists {
		params += n
	}
	if w.Within {
		clauses++
		params++
	}
	d.Input = fmt.Sprintf("端点 %d · 多值列表 %v · 限定会话 %t", w.Ends, w.Lists, w.Within)
	verdict := "拒绝"
	if learn.FitsWhere(w) {
		verdict = "允许"
	}
	d.add("compile", "把范围拆成比较条件", "addRange", "clauses := w.Ends", "每个起点和终点各占一条条件。一个列表的值再多，合起来也只有一条外层条件。", fmt.Sprintf("范围贡献 %d", w.Ends))
	d.add("params", "再数绑定参数", "selectedDocumentsParams", "params := 12 + w.Ends", "两个来源上的匹配、高亮和计数一共用十个值。页大小和偏移量另占两个位置。", fmt.Sprintf("共 %d 个绑定值", params))
	d.add("budget", "单会话还要固定身份", "_queryEvents", "if w.Within", "限定会话会再占一条条件和一个参数。七个双端范围本身已经恰好用尽十四条条件。", fmt.Sprintf("共 %d 条条件", clauses))
	d.add("check", "两个上限独立生效", "assertFts5OuterPredicateCount", "return clauses <= 14", "条件数要控制在十四条以内，绑定值不能超过三万二千七百六十六个。任意一边超出都会拒绝。", verdict)
}

func (d *example) mirrorindexExample(mode string) {
	live, disk, changed := mode == "live", mode != "gone", mode != "same"
	d.Input = fmt.Sprintf("已有旧索引 · 在线 %t · 原档存在 %t", live, disk)
	action, drop := learn.IndexLocation(live, disk, true, changed)
	d.add("disk", "从旧修订号开始", "ensurePersistentSchema", "drop = stored", "先前已经索引过 alpha。查到一行旧记录只能证明它曾经出现过，还要重新观察原始来源。", "已有持久记录")
	d.add("live", "在线时选择临时表", "ensureTemporarySchema", "case live:", "两个来源同时存在时，把在线内容放在本连接的临时表里。查询要避免再从旧档拿一条副本。", fmt.Sprintf("在线 %t", live))
	d.add("delta", "检查新增和删除", "_reconcile", "case !disk:", "原档消失要清旧记录，内容变动要替换。文件没变化时持久索引可以继续复用。", fmt.Sprintf("原档存在 %t", disk))
	d.add("apply", "确认哪张表提供命中", "_replaceLiveSession", "case !stored || stale:", "这一步只给出写入计划。真实实现还要检查整个事务成功，才能更新版本并交付结果。", fmt.Sprintf("%s · 清旧 %t", action, drop))
}

func (d *example) hitwindowExample(mode string) {
	hit, limit := 3, 5
	if mode == "tail" {
		hit, limit = 5, 4
	}
	if mode == "two" {
		limit = 2
	}
	phrase := "青🍎红绿蓝紫"
	d.Input = fmt.Sprintf("%s · 命中 %d · 预算 %d", phrase, hit, limit)
	got := learn.MarkedExcerpt(phrase, hit, limit)
	d.add("query", "设定短语命中位置", "quoteFtsData", "chars := []rune(text)", "原版将查询包装成一个短语。练习从已经命中的位置开始，用码点数清楚前面有几个字符。", fmt.Sprintf("共 %d 个码点", len([]rune(phrase))))
	d.add("anchor", "给左侧留出部分空间", "normalizeMarkedText", "start := max(0, hit-budget/3)", "把高亮标记拿掉后再定位第一个命中。这里用折叠后的短文本，向左留大约三分之一预算。", fmt.Sprintf("命中 %s", string([]rune(phrase)[hit])))
	d.add("trim", "把省略号也算进去", "makeSnippet", "if size == 0", "中段通常要留两个省略号。空间只够两格时优先保住命中本身，靠近末尾则收回右边的位置。", got)
}

func (d *example) bestmatchExample(mode string) {
	rows := []learn.MatchRow{{ID: "alpha", Count: 1, Runes: 5, Time: 15, Seq: 5}, {ID: "beta", Count: 1, Runes: 5, Time: 16, Seq: 6}}
	if mode == "all" {
		rows = append(rows, learn.MatchRow{ID: "alpha", Count: 2, Runes: 16, Time: 10, Seq: 0})
	}
	if mode == "tie" {
		rows[1].Time = 15
	}
	d.Input = fmt.Sprintf("查询 apple · %d 条候选", len(rows))
	best := learn.BestDocuments(rows)
	d.add("match", "先筛候选", "selectedDocumentsSql", "out := slices.Clone(rows)", "默认包含旧摘要遮住的行。限制只看当前状态时，第一轮就去掉这些行，获胜者可能改变。", fmt.Sprintf("保留 %d 行", len(rows)))
	d.add("rank", "按命中次数和长度竞争", "_querySessions", "return cmp.Or(", "次数多的优先，其次取文档较短的，再看时间、标识和序号。先排好序再留下各组第一名。", fmt.Sprintf("最佳命中 %d 次", best[0].Count))
	d.add("pick", "每组交付一个定位点", "_eventHit", "best = append(best, hit)", "命中只需要能指回原始事件。拿着会话和序号读邻近行，避免在列表里塞进完整历史。", fmt.Sprintf("%s/%d · %s/%d", best[0].ID, best[0].Seq, best[1].ID, best[1].Seq))
}

func (d *example) pageboundExample(mode string) {
	mark := learn.PageMark{Request: "alpha/apple", Version: 8, Offset: 2}
	request, v := "alpha/apple", 8
	if mode != "other" {
		v++
	}
	if mode == "wrong" {
		request = "beta/apple"
	}
	d.Input = fmt.Sprintf("原第 8 版 · 请求 %s · 当前第 %d 版", request, v)
	n, status := learn.ContinuePage(mark, request, v)
	d.add("bind", "先还原请求身份", "requestFingerprint", "mark.Request != request", "翻页需要同一范围、短语、筛选项和页大小。这里把这些信息缩成会话和短语两个部分。", mark.Request)
	d.add("pos", "取已经交付的条数", "page", "mark.Offset < 0", "上一页为了判断是否还有数据，可能额外观察一行。只有交给读者的两条才算进偏移。", fmt.Sprintf("已经交付 %d", mark.Offset))
	d.add("scope", "只看相关数据是否变化", "_targetObservation", "mark.Version != current", "乙会话更新不改变甲会话的版本。甲会话自己出现新内容，下一页需要重新查询。", fmt.Sprintf("原版本 %d · 现版本 %d", mark.Version, v))
	d.add("page", "区分拒绝原因", "decodeCursor", "return mark.Offset,", "请求错用优先报无效。请求相同而数据改变才报过期，两项都通过才返回先前的偏移量。", fmt.Sprintf("%d · %s", n, status))
}
