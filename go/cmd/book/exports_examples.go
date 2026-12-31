package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) exportsExample(mode string) error {
	modes := map[string][]string{
		"viewblocks": {"file", "call", "text"},
		"toolpairs":  {"reverse", "partial", "next"},
		"mdfence":    {"short", "inside", "split"},
		"argorder":   {"repeat", "leading", "plain"},
		"exporthead": {"get", "head", "bad", "absent", "error"},
		"rawprefix":  {"partial", "full", "bad"},
		"exporttree": {"root", "subs", "side"},
		"assetkey":   {"image", "file", "invalid"},
		"zipfinish":  {"ok", "missing", "damaged", "cancel"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown exports mode")
	}
	switch d.Sample {
	case "viewblocks":
		d.viewblocksExample(mode)
	case "toolpairs":
		d.toolpairsExample(mode)
	case "mdfence":
		d.mdfenceExample(mode)
	case "argorder":
		d.argorderExample(mode)
	case "exporthead":
		d.exportheadExample(mode)
	case "rawprefix":
		d.rawprefixExample(mode)
	case "exporttree":
		d.exporttreeExample(mode)
	case "assetkey":
		d.assetkeyExample(mode)
	case "zipfinish":
		d.zipfinishExample(mode)
	}
	return nil
}

func (d *example) viewblocksExample(mode string) {
	blocks := []learn.ExportBlock{{Kind: "text", Value: "price"}, {Kind: "thinking"}}
	if mode == "file" {
		blocks = append(blocks, learn.ExportBlock{Kind: "file", Value: "unit.txt"})
	}
	if mode == "call" {
		blocks = append(blocks, learn.ExportBlock{Kind: "tool-call"})
	}
	d.Input = fmt.Sprintf("price · 推理 · %d 块", len(blocks))
	body, called := learn.ExportBlocks(blocks)
	result := strings.ReplaceAll(body, "\n\n", " · ")
	if called {
		result += " · 等工具"
	}
	d.add("pick", "先选文字块", "visibleContent", "switch b.Kind", "按块类型解释每项内容。只把允许展示的类型转换为字符串，避免遍历未知字段时混入推理。", blocks[0].Value)
	d.add("attach", "保留文件提示", "labelName", "case \"image\", \"file\"", "最小例子只显示文件名。正式版本会折叠空白并补充体积等元数据，不在正文嵌入原始文件。", body)
	d.add("calls", "分开记录工具请求", "visibleContent", "called = true", "文字不为空也可能还在等工具。把调用标记独立传给选择最终回答的逻辑。", result)
}

func (d *example) toolpairsExample(mode string) {
	rows := []learn.ExportEvent{{Kind: "start"}, {Kind: "call", ID: "a"}, {Kind: "call", ID: "b"}, {Kind: "result", ID: "b", Text: "6"}}
	if mode == "next" {
		rows = append(rows, learn.ExportEvent{Kind: "start"})
	}
	if mode != "partial" {
		rows = append(rows, learn.ExportEvent{Kind: "result", ID: "a", Text: "7"})
	}
	d.Input = "a 后接 b，b 先返回"
	d.add("start", "给本回合一张空表", "collectTurns", "clear(slots)", "输入中可能出现相同调用编号。以开始事件为分界，保留旧条目，同时丢掉指向它们的索引。", "当前调用数 0")
	d.add("reserve", "调用时先占位", "toolCallId", "out = append(out, \"pending\")", "先把两个调用按发起顺序放入切片。即使第二项先完成，第一个下标也不会让给它。", strings.Join(learn.ResultOrder(rows[:3]), ","))
	d.add("fill", "按编号原地写回", "toolCallId", "out[pos] = e.Text", "只在当前索引中找位置。若上一回合的结果迟到，独立的格式化器会在新回合追加未知条目。", strings.Join(learn.ResultOrder(rows), ","))
}

func (d *example) mdfenceExample(mode string) {
	tick := string(rune(96))
	body := "7"
	if mode == "inside" {
		body = tick + tick + tick
	}
	if mode == "split" {
		body = tick + tick + "\n" + tick
	}
	d.Input = fmt.Sprintf("%q", body)
	size := learn.ResultFence(body)
	d.add("minimum", "设置最短围栏", "fenced", "size, run := 3, 0", "代码块的起点至少需要三个反引号。空字符串和普通数字都可以采用初始长度。", "初始长度 3")
	d.add("scan", "只数连续的反引号", "fenced", "run = 0", "遇到换行或普通字符就清零。换行前后的两个短串无法拼成同一个结束标记。", fmt.Sprintf("合计 %d 个，连续计数遇断点清零", strings.Count(body, tick)))
	d.add("finish", "为外层多留一位", "fenced", "size = run + 1", "当连续长度追上当前围栏时才加长。正文中即便包含完整的三反引号示例也不会提前关闭。", fmt.Sprintf("%d 个反引号", size))
}

func (d *example) argorderExample(mode string) {
	keys := []string{"z", "a"}
	if mode == "repeat" {
		keys = []string{"z", "11", "a", "8", "z"}
	}
	if mode == "leading" {
		keys = []string{"z", "01", "1"}
	}
	d.Input = strings.Join(keys, ",")
	out := learn.DisplayKeys(keys)
	d.add("record", "第一次出现决定位置", "jsonArguments", "if !seen[key]", "先用切片保存第一次见到的顺序，单独用表去重。实际的值表还会在每次重复时覆盖旧值。", fmt.Sprintf("留下 %d 个字段", len(out)))
	d.add("index", "区分索引与普通名字", "JSON.stringify", "strconv.FormatUint(value, 10)", "把十进制非负整数转回字符串。名字带有多余的前导零时，转回去就与原名不同。", "1 是索引，01 是普通名字")
	d.add("stable", "稳定排列两组字段", "JSON.stringify", "slices.SortStableFunc", "数字按数值排到前面，其余名字比较为相等。稳定排序保证它们仍按第一次见面的顺序出现。", strings.Join(out, ","))
}

func (d *example) exportheadExample(mode string) {
	method := "HEAD"
	if mode == "get" {
		method = "GET"
	}
	d.Input = method + " · session.markdown"
	valid := mode != "bad"
	exists := mode != "absent"
	failed := mode == "error"
	status, body := learn.ExportResponse(method, valid, exists, failed)
	label := "无正文"
	if body {
		label = "有正文"
	}
	d.add("parse", "校验请求", "sessionLogExportResponse", "if !valid", "先检查会话编号和该路由接受的参数。缺少必要信息时立即结束，避免触发任何存储操作。", fmt.Sprintf("参数合法 %v", valid))
	d.add("read", "区分空结果和故障", "sessionMarkdownResponse", "if readError", "会话缺失和存储故障要用不同的响应码。成功与否由请求和数据决定，不取决于方法。", fmt.Sprintf("状态码 %d", status))
	d.add("head", "按方法控制正文", "apply", "body := method != \"HEAD\"", "最后检查是否允许发送字节。只索取响应头的请求即使失败，也要隐藏错误正文。", fmt.Sprintf("%d · %s", status, label))
}

func (d *example) rawprefixExample(mode string) {
	rows := []string{"start", "text", "recovered"}
	n := 2
	if mode == "full" {
		rows[2] = "end"
		n = 3
	}
	if mode == "bad" {
		n = 4
	}
	d.Input = strings.Join(rows, ",")
	prefix := learn.ExportPrefix(rows, n)
	result := strings.Join(prefix, ",")
	if prefix == nil {
		result = "拒绝"
	}
	d.add("read", "在恢复之前记住边界", "readSessionLogText", "func ExportPrefix", "读完日志后先记住真实事件数。即使查询层稍后补出一个结束事件，磁盘上的条数也不会改变。", fmt.Sprintf("标记 %d，当前视图 %d", n, len(rows)))
	d.add("check", "拒绝不可能的长度", "readSessionLogText", "committed > len(rows)", "不可信的边界可能让切片操作越界。要先证明它介于零和当前条数之间，失败时停止。", fmt.Sprintf("可切片 %v", prefix != nil))
	d.add("write", "只写回原始事件", "serializeSessionLog", "return slices.Clone(original)", "复制切片以隔离后续替换。这里元素是不可变字符串，正式事件还要处理嵌套对象的所有权。", result)
}

func (d *example) exporttreeExample(mode string) {
	origin := "subagent"
	if mode == "side" {
		origin = "fork"
	}
	root := learn.ExportNode{ID: "root", Children: []learn.ExportNode{{ID: "a", Origin: origin, Children: []learn.ExportNode{{ID: "g", Origin: "subagent"}}}, {ID: "b", Origin: "subagent"}}}
	include := mode != "root"
	d.Input = "root → a → g，root → b"
	d.add("root", "先写根会话", "sessionLogZipEntries", "out := []string{root.ID}", "根会话无需递归就可以导出。没有显式请求后代时连查树这一动作都要省下。", root.ID)
	d.add("filter", "沿每条委派边前进", "collect", "n.Origin != \"subagent\"", "一旦遇到独立分支就跳过整个子树。即使孙节点本身属于子任务，也不能绕过父节点进入结果。", fmt.Sprintf("扩展 %v，a 来源 %s", include, origin))
	d.add("walk", "先访问孩子再访问同级", "collect", "visit(n.Children)", "先记下编号以避免重复，再读子节点。等这一侧走完才回到根会话读取下一个成员。", strings.Join(learn.ExportChildren(root, include), ","))
}

func (d *example) assetkeyExample(mode string) {
	kind := "file"
	if mode == "image" {
		kind = "image"
	}
	name := "copy.txt"
	if mode == "invalid" {
		name = "../copy.txt"
	}
	d.Input = kind + " · unit.txt / " + name
	first := learn.ArchiveKey(kind, "same", "unit.txt")
	second := learn.ArchiveKey(kind, "same", name)
	result := "2 项"
	if first == second {
		result = "1 项"
	}
	if second == "" {
		result = "拒绝"
	}
	d.add("type", "从引用里选出类型", "collectEventAttachmentRefs", "func ArchiveKey", "相同标识可能被不同类型使用。用类型区分键空间，不要把图片文件和普通文件合并。", kind)
	d.add("name", "检查叶名与身份", "ensureFileReference", "strings.ContainsAny", "这里只允许一个安全的文件名。目录分隔符和特殊路径分量都不能进入文件条目。", fmt.Sprintf("第二项合法 %v", second != ""))
	d.add("dedup", "按类型决定合并条件", "collectAttachmentRefs", "if kind == \"image\"", "图片不区分显示名。普通文件必须同时拥有相同的标识和名字，才共用一个归档条目。", result)
}

func (d *example) zipfinishExample(mode string) {
	missing, started := mode == "missing", mode != "missing"
	verified, cancel := mode == "ok", mode == "cancel"
	d.Input = fmt.Sprintf("缺失 %v，已写 %v", missing, started)
	d.add("before", "先确认能否开始", "headOf", "if missing && !started", "若对象在打开时就已缺失，可以记入清单。已经写了一部分的文件无法用同样的方式跳过。", fmt.Sprintf("可登记缺失 %v", missing && !started))
	d.add("verify", "核验最后一段", "ATTACHMENT_CORRUPT", "if missing || !verified", "读出第一段只能说明传输已经开始。字节数或摘要不符时，不允许交付这份半成品。", fmt.Sprintf("校验完成 %v", verified))
	d.add("deliver", "检查取消和提交条件", "pushStreamChunks", "if cancelled", "调用方中断时停止生产，即使此前的块全部有效也不能交付。只有全部条件满足才发布文件。", learn.ArchiveDecision(missing, started, verified, cancel))
}
