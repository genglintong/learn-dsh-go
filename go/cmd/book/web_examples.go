package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) webExample(mode string) error {
	modes := map[string][]string{
		"webroute":   {"chosen", "preferred", "missing", "none", "many"},
		"webhop":     {"relative", "scheme", "port", "foreign", "exhausted"},
		"textcap":    {"inside", "whole", "exact", "one"},
		"webvisible": {"price", "open", "root", "script"},
		"queries":    {"twice", "limit", "empty", "distinct"},
		"rankmix":    {"reverse", "first", "repeat", "solo", "small"},
		"webquote":   {"room", "half", "empty", "full"},
		"webslot":    {"full", "border", "send", "abort", "late"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown web mode")
	}
	switch d.Sample {
	case "webroute":
		d.webrouteExample(mode)
	case "webhop":
		d.webhopExample(mode)
	case "textcap":
		d.textcapExample(mode)
	case "webvisible":
		d.webvisibleExample(mode)
	case "queries":
		d.queriesExample(mode)
	case "rankmix":
		d.rankmixExample(mode)
	case "webquote":
		d.webquoteExample(mode)
	case "webslot":
		d.webslotExample(mode)
	}
	return nil
}

func (d *example) webrouteExample(mode string) {
	ready := []string{"http", "api"}
	selected, preferred := "api", "http"
	if mode != "chosen" {
		selected = ""
	}
	switch mode {
	case "missing":
		selected = "old"
	case "none":
		ready = nil
	case "many":
		preferred = ""
	}
	d.Input = fmt.Sprintf("可用 %v · 指定 %q · 偏好 %q", ready, selected, preferred)
	d.add("providers", "先列候选", "selectFetchProvider", "func ChooseWeb", "搜索和页面抓取各有自己的服务集合。这里把集合缩写成两个名字，先不发任何请求。", fmt.Sprint(ready))
	d.add("select", "检查明确选择", "resolveProvider", `if selected != ""`, "点名一个服务就要核对它是否存在。这个分支失败后换用另一个服务可能把资料发到意外的地址。", fmt.Sprintf("指定 %q · 可用 %v", selected, selected != "" && slices.Contains(ready, selected)))
	d.add("prefer", "检查默认偏好", "selectSearchProvider", "slices.Contains(ready, preferred)", "没有点名时再看当前路线有没有偏好。偏好缺失时还要检查候选总数。", fmt.Sprintf("偏好 %q · 候选 %d", preferred, len(ready)))
	d.add("route", "记录路由决定", "resolveProvider", "switch len(ready)", "以感叹号起始的是拒绝原因。读者可以先测试纯函数，接上网络时再把拒绝转换成工具错误。", learn.ChooseWeb(selected, preferred, ready))
}

func (d *example) webhopExample(mode string) {
	current := "https://shop.example:8443/list/pens"
	target, left := "../price", 2
	switch mode {
	case "scheme":
		target = "http://shop.example:8443/price"
	case "port":
		target = "https://shop.example/price"
	case "foreign":
		target = "//other.example/price"
	case "exhausted":
		left = 0
	}
	d.Input = fmt.Sprintf("当前 %s · 位置 %s · 剩 %d 次", current, target, left)
	d.add("hops", "先检查剩余次数", "followAndRead", "if remaining <= 0", "重定向回应也占资源。计数耗尽时释放响应体，停止跟随，不能再发一次探测请求。", fmt.Sprintf("可继续 %v", left > 0))
	d.add("resolve", "相对谁展开", "parseFetchUrl", "base.Parse(location)", "相对地址以当前页为基准。双斜线开头的地址虽然没有写协议，却能够改变目的主机。", target)
	d.add("origin", "决定是否发送", "isSameOrigin", "next.Scheme != base.Scheme", "对比规范化后的协议、主机和端口，三者都相同才能跟随。示范只计算决定，不实际访问网页。", learn.NextWebPage(current, target, left))
}

func (d *example) textcapExample(mode string) {
	text := "单价🌕七元"
	limit := map[string]int{"inside": 3, "whole": 4, "exact": 6, "one": 1}[mode]
	d.Input = fmt.Sprintf("读入 %s · 文本预算 %d 格", text, limit)
	d.add("bytes", "收到多少字节", "readCapped", "func WebPrefix", "网络先交付 UTF-8 编码的字节。四个汉字和一个表情在这一层一共占十六个字节。", fmt.Sprintf("%d 字节", len(text)))
	d.add("decode", "走过每个码点", "readBody", "width := utf16.RuneLen(r)", "Go 遍历字符串得到字节偏移和码点。把码点换算成协议使用的 UTF-16 单位，表情占两格。", "1 + 1 + 2 + 1 + 1 = 6")
	prefix, cut := learn.WebPrefix(text, limit)
	d.add("limit", "停在完整边界", "computeFetchOutput", "if used+width > limit", "记录能完整容纳的最长前缀。运行时还会把地址和截断说明一起计入给模型的输出上限。", fmt.Sprintf("%s · 截断 %v", prefix, cut))
}

func (d *example) webvisibleExample(mode string) {
	node := learn.WebNode{Name: "script", Text: "多买十件 · "}
	if mode == "script" {
		node.Name = "p"
	}
	old := learn.WebNode{Name: "aside", Hidden: mode != "open", Children: []learn.WebNode{{Name: "b", Text: "旧价 9 · "}}}
	root := learn.WebNode{Name: "section", Hidden: mode == "root", Children: []learn.WebNode{{Name: "p", Text: "铅笔 "}, old, node, {Name: "strong", Text: "7 元"}}}
	d.Input = fmt.Sprintf("铅笔页面 · 整页隐藏 %v · 旧价隐藏 %v · 第三项 %s", root.Hidden, old.Hidden, node.Name)
	d.add("tree", "先看父元素", "removeNonVisibleContent", "if root.Hidden", "旧价的粗体标签没有隐藏标记。父节点一旦隐藏就要整棵跳过，否则旧价会重新出现。", fmt.Sprintf("旧价的父元素隐藏 %v", old.Hidden))
	d.add("walk", "遍历可见孩子", "renderBody", "for _, child := range root.Children", "同样的文字放在脚本里要过滤，放在普通段落里可以读到。可读的文字依旧来自外部页面。", fmt.Sprintf("第三项是 %s", node.Name))
	content := learn.VisibleWebText(root)
	if content == "" {
		content = "空正文"
	}
	d.add("join", "只交付正文", "renderBody", "return b.String()", "把可见文字依次拼回正文。这里没有执行页面提出的购买动作，是否调用工具仍由外层决定。", content)
}

func (d *example) queriesExample(mode string) {
	raw, limit := []string{"铅笔", "尺子", "铅笔"}, 3
	switch mode {
	case "limit":
		limit = 2
	case "empty":
		raw[2] = " "
	case "distinct":
		raw = []string{"Pen", "pen", "pen"}
	}
	d.Input = fmt.Sprintf("检索词 %q · 最多 %d 条", raw, limit)
	d.add("check", "先数原始输入", "applyWebSearchTool", "len(raw) > limit", "工具声明描述数组的形状。还需要对原始数组设置数量限制，去重后再检查会漏掉超长的输入。", fmt.Sprintf("收到 %d 条 · 上限 %d", len(raw), limit))
	d.add("terms", "检查有没有空白词", "parseSearchArgs", "strings.TrimSpace(query)", "先完整地检查输入，再发第一条请求。比较时要保留原文，不能自行转换大小写或改变词义。", fmt.Sprintf("最后一条 %q", raw[len(raw)-1]))
	queries, ok := learn.PrepareQueries(raw, limit)
	value := "拒绝 · 发出 0 条"
	if ok {
		value = strings.Join(queries, " · ")
	}
	d.add("send", "构造请求列表", "runSearchQueries", "ready = append(ready, query)", "用集合判断是否见过，再把第一次出现的有效词放入切片，后面按这个顺序给并发结果分配位置。", value)
}

func (d *example) rankmixExample(mode string) {
	order := []int{1, 0}
	groups := [][]string{{"A", "B"}, {"C", "D"}}
	limit := 3
	switch mode {
	case "first":
		order = []int{0, 1}
	case "repeat":
		groups[1][1] = "A"
	case "solo":
		groups[1] = nil
	case "small":
		limit = 2
	}
	d.Input = fmt.Sprintf("两组候选 %v · 最多 %d 条 · 查询 %d 先回来", groups, limit, order[0]+1)
	slots := make([][]string, 2)
	for _, i := range order {
		slots[i] = groups[i]
		d.add("receive", fmt.Sprintf("放回第 %d 组", i+1), "runSearchQueries", "for _, group := range groups", "收到结果时按发出查询时的序号归位。即使第二组先回来，它也不能占据第一组的位置。", fmt.Sprint(slots))
	}
	d.add("turn", "每轮只取同一名次", "mergeSearchResults", "link := group[rank]", "先取各组第一名，再取各组第二名。某组已经没有下一条时，继续轮到其他组。", fmt.Sprint(slots))
	links, cut := learn.InterleaveLinks(slots, limit)
	d.add("merge", "最后一个链接见过吗", "mergeSearchResults", "if seen[link]", "先判断重复再检查容量。已经留在列表里的同一页不会增加一次遗漏，新地址才会触发截断。", fmt.Sprintf("%s · 截断 %v", strings.Join(links, " "), cut))
}

func (d *example) webquoteExample(mode string) {
	raw, summary, limit := "价签写着 7 元", " 价格🌕优惠 ", 5
	switch mode {
	case "half":
		limit = 4
	case "empty":
		summary = "  "
	case "full":
		limit = 6
	}
	d.Input = fmt.Sprintf("原始摘录 %q · 摘要 %q · 上限 %d", raw, summary, limit)
	d.add("source", "先确定原始摘录", "citationSnippets", "func QuoteSource", "原生搜索会尝试从引文中补齐空摘录。这里从已经得到原摘录的阶段开始，先把它单独留好。", raw)
	d.add("fold", "清理摘要空白", "modelSource", "strings.Fields(summary)", "只有摘要需要折叠连续空白。摘要为空时回退到原摘录，不能把界面展示的文字改短。", fmt.Sprintf("%q", strings.Join(strings.Fields(summary), " ")))
	model, reader := learn.QuoteSource(summary, raw, limit)
	d.add("model", "准备下一步上下文", "formatSearchOutput", "WebPrefix(clean, limit)", "当摘要超出上限，要提前留一个位置给省略号。落在表情中间的边界要向前退一格。", model)
	d.add("compare", "并排看两种输出", "searchMetaFromValue", "return clean, snippet", "左侧是模型得到的摘录或摘要，右侧是展示层保留的原摘录。完整工具还要给两边绑定相同的网址。", model+" · "+reader)
}

func (d *example) webslotExample(mode string) {
	now := map[string]int{"full": 80, "border": 1000, "send": 1001, "abort": 80, "late": 1300}[mode]
	starts := []int{0, 20}
	d.Input = fmt.Sprintf("已发送 %v · 每秒 2 次 · 现在 %d 毫秒", starts, now)
	d.add("window", "按发送起点计数", "dispatchDeepSeekWeb", "func RequestSlot", "这里限制单位时间的请求起点。即使前一次响应立即返回，那个发送时间仍会占用窗口里的位置。", fmt.Sprint(starts))
	d.add("check", "清走过期的起点", "waitForRequestSlot", "starts[0] < now-1000", "最老的时间戳恰好落在一秒前时仍然计数。窗口向前再走一毫秒，才能移走这一项。", fmt.Sprintf("保留不小于 %d 的起点", now-1000))
	kept, delay := learn.RequestSlot(starts, now, 2, mode == "abort")
	result := "立即发送"
	if delay > 0 {
		result = fmt.Sprintf("等待 %d 毫秒", delay)
	} else if delay < 0 {
		result = "已取消"
	}
	d.add("send", "等待后重新竞争", "abortableDelay", "if canceled", "撤销者离开时没有用掉名额。睡醒的调用还要重新检查窗口，防止与刚获得锁的调用同时超额。", fmt.Sprintf("%s · %v", result, kept))
}
