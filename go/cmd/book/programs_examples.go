package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) programsExample(mode string) error {
	modes := map[string][]string{
		"ptcroot":   {"program", "native", "double", "missing"},
		"ptctype":   {"file", "line", "custom"},
		"ptccopy":   {"shadow", "copy", "both"},
		"ptcretain": {"before", "after", "zero"},
		"ptcfreeze": {"edit", "original", "bad"},
		"ptclimit":  {"half", "short", "spent", "cap"},
		"ptcready":  {"wait", "ready", "one"},
		"ptcvalue":  {"line", "failed", "text"},
		"ptcbytes":  {"one", "more", "breakline", "none"},
		"ptcimage":  {"image", "merge", "two"},
		"ptcstop":   {"quota", "timeout", "fresh", "errorcase"},
		"ptcreplay": {"done", "pending", "wrong", "repeat"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown programs mode")
	}
	switch d.Sample {
	case "ptcroot":
		d.ptcrootExample(mode)
	case "ptctype":
		d.ptctypeExample(mode)
	case "ptccopy":
		d.ptccopyExample(mode)
	case "ptcretain":
		d.ptcretainExample(mode)
	case "ptcfreeze":
		d.ptcfreezeExample(mode)
	case "ptclimit":
		d.ptclimitExample(mode)
	case "ptcready":
		d.ptcreadyExample(mode)
	case "ptcvalue":
		d.ptcvalueExample(mode)
	case "ptcbytes":
		d.ptcbytesExample(mode)
	case "ptcimage":
		d.ptcimageExample(mode)
	case "ptcstop":
		d.ptcstopExample(mode)
	case "ptcreplay":
		d.ptcreplayExample(mode)
	}
	return nil
}

func (d *example) ptcrootExample(mode string) {
	native := mode == "native" || mode == "double"
	program, engine := mode != "native", mode != "missing"
	names := []string{"read", "write"}
	d.Input = fmt.Sprintf("native %t · PTC %t · 引擎 %t", native, program, engine)
	out := learn.PublicEntry(native, program, engine, names)
	result := strings.Join(out, " · ")
	if out == nil {
		result = "拒绝配置"
	}
	d.add("names", "先看工具放在哪", "PtcToolRegistry", "func PublicEntry", "同一个工具集合有两种用途。先数内层能力，再检查模型能直接调用哪些名字。", strings.Join(names, " · "))
	d.add("roots", "挑出唯一的注册表", "mountRoot", "if native == program", "两种模式都打开或都关闭会使入口归属不明。程序模式还要确认执行器已经就位。", fmt.Sprintf("唯一入口 %t", native != program))
	d.add("entry", "交给模型", "getAll", "return []string{\"run_code\"}", "进入程序模式后，内层的文件操作要通过程序发起。直接请求文件工具将遇到未知工具。", result)
}

func (d *example) ptctypeExample(mode string) {
	name, kind, required := "file_path", "string", true
	if mode == "line" {
		name, kind, required = "offset", "integer", false
	}
	if mode == "custom" {
		name, kind, required = "data", "object", false
	}
	d.Input = name + " · " + kind
	result := learn.BindingType(name, kind, required)
	d.add("schema", "从字段约束出发", "renderSupportedSchema", "func BindingType", "即使只画一个字段，也需要把类型和是否必填分开。缺省与传入零是两个状态。", kind)
	d.add("map", "找到对应的类型", "jsonSchemaToTs", "if kind == \"integer\"", "TypeScript 用 number 表示此处的整数。课程小函数对未知输入用通用 JSON 值，完整实现还会进入对象。", strings.Split(result, ": ")[1])
	d.add("optional", "合成字段签名", "ToolArgsMap", "name += \"?\"", "可选字段带问号。把这行放入参数表以后，程序就能按工具名查出调用签名。", result)
}

func (d *example) ptccopyExample(mode string) {
	old := []string{"price", "qty"}
	names := []string{"price"}
	if mode == "copy" {
		names = nil
	}
	if mode == "both" {
		names = old
	}
	d.Input = fmt.Sprintf("已有 %v · 新声明 %v", old, names)
	carried := learn.ScopeInputs(old, names)
	result := strings.Join(carried, " · ")
	if len(carried) == 0 {
		result = "无旧名"
	}
	d.add("parse", "找到旧环境的入口", "scanProgram", "func ScopeInputs", "保留上次已初始化的名字。这一步只传名字，真实的值仍待旧程序的读取闭包提供。", fmt.Sprint(old))
	d.add("hide", "标出即将重声明的名字", "bindingNames", "hidden[k] = true", "这里专看同名词法声明。标记项由新代码自己建立，不给它再生成一份同名局部变量。", fmt.Sprint(names))
	d.add("carry", "把其余变量带进去", "buildProgramSource", "if !hidden[k]", "新变量会遮住同名旧变量。先前保存的函数还在原作用域里读值，两个价格可以并存。", result)
}

func (d *example) ptcretainExample(mode string) {
	previous := map[string]int{"price": 6}
	newPrice := 8
	if mode == "zero" {
		newPrice = 0
	}
	next := map[string]*int{"price": &newPrice}
	if mode == "before" {
		next["price"] = nil
	}
	d.Input = fmt.Sprintf("旧价 6 · 新价 %d · 已初始化 %t", newPrice, next["price"] != nil)
	kept := learn.AfterProgram(previous, next)
	d.add("save", "先记旧值", "compile", "maps.Clone(old)", "把旧表作为下一份表的起点。即使程序中断，尚未成功替换的名字也有可回退的值。", fmt.Sprint(previous["price"]))
	d.add("read", "读取初始化状态", "adoptCompiled", "if v != nil", "用空指针模拟读取函数抛错。有效零值的指针仍然存在，这样可以正确表示价格归零。", fmt.Sprintf("可读取 %t", next["price"] != nil))
	d.add("merge", "只替换读到的值", "currentValue", "next[k] = *v", "最后只看本次能读到什么。发生异常的位置会改变保留结果，整段成功与否不足以判断。", fmt.Sprintf("price = %d", kept["price"]))
}

func (d *example) ptcfreezeExample(mode string) {
	row := map[string]any{"path": "a"}
	args := map[string]any{"file": row}
	if mode == "bad" {
		args["value"] = func() {}
	}
	d.Input = "子调用 #1 · file.path = a"
	copy, ok := learn.FreezeArgs(args)
	if mode == "edit" {
		row["path"] = "b"
	}
	result := "不派发"
	if ok {
		result = fmt.Sprint("工具读 ", copy["file"].(map[string]any)["path"])
	}
	d.add("wire", "在等待之前拍快照", "snapshotPtcJsonValue", "json.Marshal(arg)", "发起动作时冻结对象。函数没有对应的普通 JSON 值，拒绝这个参数比偷偷丢掉它容易诊断。", fmt.Sprintf("可序列化 %t", ok))
	d.add("edit", "修改原始的嵌套对象", "jsonNormalizeArgs", "var copy map[string]any", "只复制最外层映射会让新旧对象仍然指向同一份文件参数。尝试在排队期间改名。", fmt.Sprint("当前名字 ", row["path"]))
	d.add("send", "从快照交给执行器", "subCallId", "return copy, true", "工具和日志各自拿快照。在界面上找到这次发起的编号时，必须还能知道真正读的是哪个文件。", result)
}

func (d *example) ptclimitExample(mode string) {
	ms, used := 30000, 0
	if mode == "short" {
		ms = 29000
	}
	if mode == "spent" {
		used = 1
	}
	if mode == "cap" {
		ms = 120000
	}
	d.Input = fmt.Sprintf("%d ms · 每分钟 2 次 · 已试 %d 次", ms, used)
	budget := min(ms, 60000)
	limit := learn.CallAllowance(budget, 2, 0)
	left := learn.CallAllowance(budget, 2, used)
	d.add("cap", "先应用部署上限", "defaultMs", "func CallAllowance", "本例部署最多运行一分钟。请求的时间再长，也只能用实际分配到的时间算次数。", fmt.Sprintf("生效 %d ms", budget))
	d.add("floor", "整次记账", "maxSubCalls", "limit := timeoutMS", "按生效的毫秒数计费，向下取整。这里能出现一次也调不了的短预算，程序仍可纯计算。", fmt.Sprintf("共 %d 次", limit))
	d.add("charge", "扣除已经尝试的次数", "ToolCallLimitExceededError", "max(0, limit-attempts)", "每次尝试都占一个编号。工具出错也消费额度，超额时取消程序，不能靠捕获异常不断重试。", fmt.Sprintf("剩 %d 次", left))
}

func (d *example) ptcreadyExample(mode string) {
	order := []string{"单价", "数量"}
	done := map[string]bool{"数量": mode != "one", "单价": mode != "wait"}
	d.Input = fmt.Sprintf("单价 %t · 数量 %t", done["单价"], done["数量"])
	ready := learn.ReadyPrefix(order, done)
	result := strings.Join(ready, " · ")
	if len(ready) == 0 {
		result = "先等单价"
	}
	d.add("launch", "记录先后顺序", "exclusiveActive", "range order", "两个只读动作可以一起执行。把发起顺序留在独立队列里，不能依靠完成回调的顺序。", fmt.Sprint(order))
	d.add("head", "检查队首是否完成", "commitHead", "if !settled[id]", "遇到第一项未完成的工作就停，即便后面已经有结果也不能穿过这个位置。", fmt.Sprintf("单价就绪 %t", done["单价"]))
	d.add("commit", "提交连续前缀", "drainDispatches", "append(ready, id)", "现在能交付的只有前缀。完整实现还要等独占动作结束、结算钩子和日志排空。", result)
}

func (d *example) ptcvalueExample(mode string) {
	line := "6"
	if mode == "text" {
		line = "six"
	}
	bad := mode == "failed"
	d.Input = fmt.Sprintf("首行 %s · 读取失败 %t", line, bad)
	number, preview, ok := learn.ReadValue(line, "1 │ "+line, bad)
	result := "保留预览"
	if bad {
		result = "捕获错误"
	} else if ok {
		result = fmt.Sprintf("总价 %d", number*7)
	}
	d.add("branch", "区分工具失败", "settle", "if failed", "先看读取是否成功。文件不存在时程序会走异常路径，没有可拿来继续计算的价格。", fmt.Sprintf("有文件 %t", !bad))
	d.add("value", "直接读取行字段", "PtcInspectableValue", "strconv.Atoi", "展示里有行号，值里是文件原文。只从原文做数值转换，避免把行号当成价格。", fmt.Sprintf("预览 %q", preview))
	d.add("calc", "用数字继续计算", "ToolCallError", "return value, preview, true", "文件里写了单词时工具仍然读取成功。数字转换由程序处理，预览仍可用来解释原因。", result)
}

func (d *example) ptcbytesExample(mode string) {
	limit := map[string]int{"one": 7, "more": 8, "breakline": 10, "none": 6}[mode]
	d.Input = fmt.Sprintf("价7↵ · %d 字节", limit)
	kept := learn.InspectPrefix("价7\n", limit)
	result := strings.ReplaceAll(kept, "\n", "↵")
	if result == "" {
		result = "不保留"
	}
	d.add("reserve", "先留出结构开销", "OutputLedger", "budget := maximum - 4", "这里只放一条文字，外面的数组和字符串引号共占四个字节。增加第二条还要再给逗号留位。", fmt.Sprintf("净余 %d 字节", limit-4))
	d.add("cost", "比较下一个完整字符", "serializedCharacterBytes", "cost := len(string(r))", "一个汉字用三个字节，数字七用一个，换行转义后用两个。不能按字符个数平均分配。", "3 + 1 + 2")
	d.add("clip", "到边界立刻停下", "truncateJsonStringBytes", "if cost > budget", "一旦下一个完整字符放不下就结束，后面的数字再短也不跳读。用箭头标出实际保留下来的换行。", result)
}

func (d *example) ptcimageExample(mode string) {
	items := []learn.Shown{{Text: "单"}, {Text: "价"}, {Image: "图"}, {Text: "合计"}}
	if mode == "merge" {
		items[2] = learn.Shown{}
	}
	if mode == "two" {
		items = []learn.Shown{{Image: "图一"}, {Image: "图二"}}
	}
	d.Input = fmt.Sprintf("%d 个原始块", len(items))
	result := learn.GroupOutput(items)
	d.add("source", "识别内容种类", "programImage", "range items", "图片引用必须来自真实附件。这个小例子用图名代替引用，让你先专注内容的顺序。", fmt.Sprintf("首块是图 %t", items[0].Image != ""))
	d.add("flush", "遇到图片清空文字缓冲", "renderRunOutput", "if b.Image != \"\"", "连续文字只积累。图片到来时先交付前面的非空文字，再把图片作为一个独立块放进去。", fmt.Sprintf("交付 %d 块", len(result)))
	d.add("last", "收下最后一段", "renderRunOutput", "return chunks", "用空缓冲结束时不追加多余的空白块。用文字结束时别忘记还有未交出的尾段。", strings.Join(result, " · "))
}

func (d *example) ptcstopExample(mode string) {
	end := map[string]string{"fresh": "ok", "timeout": "timeout", "quota": "quota", "errorcase": "exception"}[mode]
	persistent := mode != "fresh"
	d.Input = fmt.Sprintf("保留模式 %t · %s", persistent, end)
	keep := learn.KeepProgram(persistent, end)
	result := "新建环境"
	if keep {
		result = "沿用环境"
	}
	d.add("owner", "检查环境归谁", "PtcCalls", "if !persistent", "独立模式在本次运行结束后释放所有绑定。持久模式把能否复用的问题留给收尾路径。", fmt.Sprintf("可持久 %t", persistent))
	d.add("stop", "辨认停止原因", "limitError", "switch ending", "额度停止可以回到桥接边界完成交接，程序异常也可能留下已经初始化的变量。强制中断没有这个保证。", end)
	d.add("reuse", "为下一次选择环境", "reset", "case \"ok\", \"exception\", \"quota\"", "这个决策描述课程的隔离运行时。释放堆只会清空变量，已经写入的文件和工具事件依然存在。", result)
}

func (d *example) ptcreplayExample(mode string) {
	events := []learn.ProgramEvent{{Kind: "tool/call", Call: "total"}, {Kind: "tool/ptc-dispatch-start", Call: "total:ptc:1"}, {Kind: "tool/ptc-dispatch", Call: "total:ptc:1", Text: "6"}}
	key := "total"
	if mode == "wrong" {
		key = "other"
	}
	outer := learn.ProgramEvent{Kind: "tool/result", Call: key, Text: "42"}
	if mode != "pending" {
		events = append(events, outer)
	}
	if mode == "repeat" {
		events = append(events, outer)
	}
	d.Input = fmt.Sprintf("%d 条事件 · 外层 total", len(events))
	history := learn.ProgramHistory(events)
	result := "等待外层结果"
	if len(history) > 0 {
		result = "模型看见 " + strings.Join(history, " · ")
	}
	d.add("ask", "记录待配对的调用", "parentCallId", "case \"tool/call\"", "只把模型发起的外层调用放进待配对集合。子调用的编号可以用于审计，却没有对应的模型请求。", events[0].Call)
	d.add("inner", "跳过中间结果", "rootCallId", "case \"tool/result\"", "子读取留下了原始数字，模型只需要最后的总价。按事件类型决定是否尝试匹配待处理的调用。", events[2].Call)
	d.add("restore", "只消费一次结果", "runController", "delete(pending, e.Call)", "这个小例子把多余结果忽略。正式恢复还会检查来源、错误与内容是否相符，整个过程不重新执行程序。", result)
}
