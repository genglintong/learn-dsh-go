package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/internal/search"
	"dsh-lesson/learn"
)

// The reader accepts a fixed scenario only. No search program or directory
// from a web request is handed to the operating system.
func (d *example) searchExample(mode string) error {
	modes := map[string][]string{
		"argv":     {"dash", "space", "list", "negative"},
		"exitcode": {"empty", "pattern", "lost", "stop", "dir", "ok"},
		"record":   {"hit", "bytes", "skip", "missing", "empty"},
		"sample":   {"four", "two", "five", "all"},
		"card":     {"edge", "fit", "cut", "one", "inherited"},
		"locate":   {"blind", "other", "old", "fresh", "paths"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown search mode")
	}
	switch d.Sample {
	case "argv":
		d.argvExample(mode)
	case "exitcode":
		d.exitcodeExample(mode)
	case "record":
		d.recordExample(mode)
	case "sample":
		d.sampleExample(mode)
	case "card":
		d.cardExample(mode)
	case "locate":
		d.locateExample(mode)
	}
	return nil
}

func (d *example) argvExample(mode string) {
	pattern, filter, root := "-total", "*.{go,js}", "-dir here"
	switch mode {
	case "space":
		pattern, filter, root = " ", "", ""
	case "list":
		filter = "*.go,*.js"
	case "negative":
		filter = "!*.go"
	}
	d.Input = fmt.Sprintf("pattern=%q include=%q path=%q", pattern, filter, root)
	d.add("input", "先看搜索内容", "parseGrepArgs", "func GrepArgs(", "空格可以作为被搜索的内容，不能把全部字段无条件去空格。", fmt.Sprintf("pattern = %q", pattern))
	valid := learn.OneGlob(filter)
	d.add("filter", "过滤条件是否只有一个", "validateInclude", "func OneGlob(", "花括号内的逗号留在表达式中，顶层逗号和前导感叹号会被拦住。", fmt.Sprintf("OneGlob = %t", valid))
	args, ok := learn.GrepArgs(pattern, filter, root)
	if !ok {
		d.add("stop", "停在输入检查", "parseGrepArgs", "return nil, false", "无效的过滤器在这里已经有足够的信息拒绝，不必先启动进程。", "拒绝 · 不启动进程")
		return
	}
	d.add("options", "把内容固定成选项的值", "buildGrepCommand", "args := []string", "不用 shell 切词，也无需插入引号。每一个切片元素都只表示一个参数。", fmt.Sprintf("%q", args))
	last := args[len(args)-1]
	if root == "" {
		last = fmt.Sprintf("%q", last)
	}
	d.add("final", "将切片交给宿主", "spawnRipgrep", "return args, true", "搜索程序由部署方选择。切片还包含固定选项，阻止本机配置改变这次查找。", fmt.Sprintf("%d 个参数 · %s", len(args), last))
}

func (d *example) exitcodeExample(mode string) {
	r := map[string]learn.SearchEnd{
		"empty": {Exit: 1}, "pattern": {Exit: 2, ErrText: "regex parse error"}, "lost": {Exit: 1, Lost: true}, "stop": {Exit: -1, Aborted: true}, "dir": {Exit: 2, ErrText: "no such file"}, "ok": {},
	}[mode]
	d.Input = fmt.Sprintf("%+v", r)
	d.add("wait", "收集结束事实", "runRipgrep", "func InspectExit(", "先收集两个输出管道的结果，进程状态和完整性都是输入。", fmt.Sprintf("exit %d · lost=%t", r.Exit, r.Lost))
	d.add("cancel", "先判断取消", "outcome.exitCode", "if r.Aborted", "中断发生在子进程收尾之前时，不能只看最终的数字退出码。", fmt.Sprintf("aborted=%t", r.Aborted))
	anchor, ref, note := "if r.Aborted", "outcome.exitCode", "调用被取消，尚未完成的输出不能用来生成完整的搜索结果。"
	switch {
	case r.Aborted:
	case r.Exit > 1:
		anchor, ref, note = "if r.Exit !=", "classifyRunFailure", "异常退出时从错误片段判断模式问题，不能把目录错误当成没有命中。"
	case r.Lost:
		anchor, ref, note = "if r.Lost", "completeStdout", "虽然退出码通常表示没有命中，但原始记录丢失时必须先报完整性错误。"
	case r.Exit == 1:
		anchor, note = "if r.Exit == 1", "检查原始输出完整后，数字一代表空结果。调用者可以改换关键词继续。"
	default:
		anchor, note = "return \"parse\"", "进程正常结束且输出完整。下一步才能从原始记录中逐行解析出匹配。"
	}
	d.add("class", "向模型解释结果", ref, anchor, note, learn.InspectExit(r))
}

func (d *example) recordExample(mode string) {
	data := map[string]string{"hit": `{"text":"X中😀end\r\n"}`, "bytes": `{"bytes":"//8="}`, "empty": `{"text":""}`, "missing": "{}"}[mode]
	raw := `{"type":"match","data":{"path":{"text":"a:1.go"},"line_number":9,"lines":` + data + "}}"
	if mode == "skip" {
		raw = `{"type":"summary"}`
	}
	d.Input = raw
	hit, status := learn.DecodeHit(raw)
	d.add("one", "取一条 JSON 记录", "parseGrepMatches", "func DecodeHit(", "路径本身可以带有冒号。使用记录中的具名字段避免按冒号拆错。", "1 条记录")
	d.add("type", "判断记录类型", "parseRecord", "if r.Type !=", "只有命中事件才需要路径和行号。收尾信息允许直接跳过，继续解码下一条。", map[bool]string{true: "summary", false: "match"}[mode == "skip"])
	if status == "skip" {
		d.add("skip", "跳过统计信息", "parseRecord", "return SearchHit{}, \"skip\"", "已经读到有效事件，它只描述统计结果，不参与命中数的计算。", "skip · 继续")
		return
	}
	if status == "invalid" {
		d.add("invalid", "内容字段不全", "parseRecord", "default:", "缺少文本和字节两种字段，不能把坏记录冒充为正常的空行。", "invalid · 停止")
		return
	}
	shown := hit.Text
	if mode == "hit" {
		shown = search.Preview(shown, 6)
	}
	if shown == "" {
		shown = "空文本"
	}
	d.add("decode", "保留原始位置", "parseRecord", "hit := SearchHit", "行号直接来自命中记录，按内容推断或给事件重新编号都会丢失源位置。", fmt.Sprintf("%s · %d", hit.Path, hit.Number))
	d.add("preview", "交付可见内容", "previewLine", "return hit, \"keep\"", "基础函数返回可用行。此处再用进阶代码模拟预览，只有长文本场景把上限降到六字节。", fmt.Sprintf("%s · 第 %d 行 · %s", hit.Path, hit.Number, shown))
}

func (d *example) sampleExample(mode string) {
	limit := map[string]int{"four": 4, "two": 2, "five": 5, "all": 6}[mode]
	paths := []string{"a/1", "a/2", "b/1", "a/3", "README", "b/2"}
	d.Input = fmt.Sprintf("%s · 名额 %d", strings.Join(paths, " "), limit)
	d.add("root", "使用搜索根内的相对路径", "relativeToSearchRoot", "func SpreadPaths(", "如果显式给出根目录，要先从键中扣掉公共前缀。这里已经是相对路径。", "6 条路径")
	d.add("threshold", "需要采样吗", "globCardPage", "if limit >=", "只有超出展示位置并启用分组采样，才有理由改变原有的完整顺序。", fmt.Sprintf("%d 个位置", limit))
	output := learn.SpreadPaths(paths, limit)
	if limit >= len(paths) {
		d.add("full", "保留原顺序", "globCardPage", "return paths", "全部装下时无需抽样，保留各项的原始修改时间次序即可。", strings.Join(output, " "))
		return
	}
	d.add("groups", "按第一段分组", "topLevelSegment", "strings.Cut(", "根目录中的普通文件也能独立成组。首次出现决定三组的先后。", "a × 3 · b × 2 · README × 1")
	count := min(3, limit)
	d.add("slots", "每个活跃组轮到一次", "sampleAcrossTopLevel", "for remaining :=", "第一轮按首次出现顺序走。名额用完即停，暂时还有余量的组进入下一轮。", fmt.Sprintf("第一轮 %d · 剩余 %d", count, limit-count))
	d.add("merge", "按组拼接展示", "formatGlobOutput", "return keep", "分配时轮流走，展示时将同组放回一起。这个样本不能证明其他文件不存在。", strings.Join(output, " "))
}

func (d *example) cardExample(mode string) {
	paths := []string{"货.go", "b.go", "c.go"}
	total := 3
	if mode == "inherited" {
		total = 8
	}
	full := learn.PathCard{Shape: "paths", Paths: paths, Total: total, Truncated: total > len(paths)}
	budget := map[string]int{"edge": 77, "fit": 78, "cut": 76, "one": 1, "inherited": 999}[mode]
	d.Input = fmt.Sprintf("%s · 总计 %d · 预算 %d 字节", strings.Join(paths, " "), total, budget)
	d.add("source", "先读正文的截断标记", "globSearchMeta", "card := PathCard", "卡片要保留正文原先的状态。预算再多也不能把正文没有的路径补回去。", fmt.Sprintf("%d / %d · %t", len(paths), total, full.Truncated))
	d.add("size", "计算完整 JSON 开销", "metaBytes", "if card.Size()", "序列化后再按字节比较。引号、布尔值、键名和中文字符的开销都包括在内。", fmt.Sprintf("实际 %d · 上限 %d", full.Size(), budget))
	out := learn.BoundCard(paths, total, budget)
	where := "return card"
	if full.Size() > budget {
		full.Truncated = true
		d.add("cut", "先切换布尔值", "capMetaBytes", "card.Truncated = true", "把 false 换成 true 本身少用一个字节。到这里才有依据决定是否删路径。", fmt.Sprintf("标记后 %d 字节", full.Size()))
		where = "for len(card.Paths)"
	}
	d.add("count", "核对保留的完整项", "capMetaBytes", where, "从末尾移除完整的项。第一项即便超过软预算也会留着，正文仍保持原样。", fmt.Sprintf("%d 字节 · %d 条 · %t", out.Size(), len(out.Paths), out.Truncated))
}

func (d *example) locateExample(mode string) {
	const path = "lib/price.go"
	r := []learn.FileReceipt{{Tool: "glob", Path: path, OK: true}}
	if mode != "paths" {
		r = append(r, learn.FileReceipt{Tool: "grep", Path: path, OK: true})
	}
	switch mode {
	case "fresh":
		r = append(r, learn.FileReceipt{Tool: "read", Path: path, Version: "v2", OK: true})
	case "old":
		r = append(r, learn.FileReceipt{Tool: "read", Path: path, Version: "v1", OK: true})
	case "other":
		r = append(r, learn.FileReceipt{Tool: "read", Path: "other.go", Version: "v2", OK: true})
	}
	d.Input = fmt.Sprintf("目标 %s · 当前 v2 · %+v", path, r)
	d.add("root", "先看候选文件", "applyGlobTool", "func RepairAction(", "路径列表只表示这些名字出现过，尚未获得编辑需要的文件版本。", path)
	if mode != "paths" {
		d.add("hit", "按内容确认定义", "applyGrepTool", "located = true", "命中行帮助定位目标文件。模型随后可以显式读取它周围的内容。", "Line 2 · func Total")
	}
	observed := "暂无目标版本"
	if mode == "old" {
		observed = "v1"
	}
	if mode == "fresh" {
		observed = "v2"
	}
	d.add("read", "检查同一路径的读取", "fs/observed", "if !r.OK ||", "只有成功读到目标文件才给这个决策增加版本信息。读另一份同版本的文件也无效。", observed)
	next := learn.RepairAction(path, "v2", r)
	explanation := map[string]string{"grep": "定位定义", "read": "尚无观察", "reread": "版本变化", "edit": "可以尝试"}[next]
	anchor := map[string]string{"grep": "return \"grep\"", "read": "return \"read\"", "reread": "return \"reread\"", "edit": "return \"edit\""}[next]
	d.add("choice", "选择有依据的下一步", "editIntent", anchor, "这是修复任务的教学决策。写入前宿主还要再次检查观察归属和磁盘版本。", next+" · "+explanation)
}
