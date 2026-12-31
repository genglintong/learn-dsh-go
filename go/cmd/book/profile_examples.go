package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) profileExample(mode string) error {
	modes := map[string][]string{
		"patchorder":   {"replace", "empty", "omit"},
		"editaddress":  {"two", "one", "three", "blank"},
		"inherited":    {"local", "base", "other"},
		"literalpatch": {"expression", "plain", "reject"},
		"resetpatch":   {"repeat", "disabled", "insert"},
		"ownentry":     {"owned", "inherited", "missing"},
		"lockowner":    {"left", "alive", "partial", "self"},
		"lockrelease":  {"again", "once", "both"},
		"patchguard":   {"ok", "overlay", "conflict"},
		"reactivate":   {"ok", "recover", "changed", "broken"},
		"savedefault":  {"skip", "off", "empty"},
		"saveticket":   {"first", "last", "all", "ok"},
		"picker":       {"mixed", "empty", "both"},
		"loginmodel":   {"initial", "api", "saved", "none"},
		"choiceroute":  {"matched", "other", "retired", "implicit"},
		"nextadapter":  {"during", "next", "last"},
		"choicereplay": {"pending", "recorded", "fresh", "empty"},
		"answerroute":  {"answered", "attempt", "fallback", "partial"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown profile mode")
	}
	switch d.Sample {
	case "patchorder":
		d.patchorderExample(mode)
	case "editaddress":
		d.editaddressExample(mode)
	case "inherited":
		d.inheritedExample(mode)
	case "literalpatch":
		d.literalpatchExample(mode)
	case "resetpatch":
		d.resetpatchExample(mode)
	case "ownentry":
		d.ownentryExample(mode)
	case "lockowner":
		d.lockownerExample(mode)
	case "lockrelease":
		d.lockreleaseExample(mode)
	case "patchguard":
		d.patchguardExample(mode)
	case "reactivate":
		d.reactivateExample(mode)
	case "savedefault":
		d.savedefaultExample(mode)
	case "saveticket":
		d.saveticketExample(mode)
	case "picker":
		d.pickerExample(mode)
	case "loginmodel":
		d.loginmodelExample(mode)
	case "choiceroute":
		d.choicerouteExample(mode)
	case "nextadapter":
		d.nextadapterExample(mode)
	case "choicereplay":
		d.choicereplayExample(mode)
	case "answerroute":
		d.answerrouteExample(mode)
	}
	return nil
}

func (d *example) patchorderExample(mode string) {
	base := map[string]string{"price": "12", "label": "茶"}
	row := map[string]string{"price": "15"}
	if mode == "empty" {
		row = map[string]string{}
	}
	if mode == "omit" {
		row = nil
	}
	d.Input = fmt.Sprintf("底价 12，补丁存在 %t，字段 %d", row != nil, len(row))
	got := learn.ApplySettings(base, row)
	out := "显式清空"
	if len(got) > 0 {
		out = "价格 " + got["price"] + "，标签缺省"
		if label := got["label"]; label != "" {
			out = "价格 " + got["price"] + "，标签 " + label
		}
	}
	d.add("layers", "排好顺序", "readProfilePatches", "for _, layer := range layers", "先从部署包得到带标签的价格，再看当前配置是否提供了下一层，调换顺序就会改变结果。", "底层 "+base["label"]+" "+base["price"])
	d.add("missing", "判断存在性", "composeEntries", "if layer == nil", "缺少配置时原值继续生效，显式空表也有意义。单看字段数会把两种输入混在一起。", fmt.Sprintf("跳过本层 %t", row == nil))
	d.add("whole", "替换整个对象", "applyEntryPatches", "current = maps.Clone(layer)", "这里的字段都属于一次配置替换。减掉标签后它不再出现在最终结果，原始对象仍可复用。", out)
}

func (d *example) editaddressExample(mode string) {
	ids := []string{"price", "stock"}
	switch mode {
	case "two":
		ids = append(ids, "price")
	case "three":
		ids = append(ids, "price", "price")
	case "blank":
		ids[0] = ""
	}
	d.Input = fmt.Sprintf("%q", ids)
	count := 0
	for _, id := range ids {
		if id == "price" {
			count++
		}
	}
	valid := learn.EditAddresses(ids)
	d.add("collect", "收集候选项", "flatten", "func EditAddresses", "这里的列表已经按遍历顺序铺开。原版的候选来自加载器，分组内的条目也需要参与判断。", fmt.Sprintf("候选 %d 项", len(ids)))
	d.add("count", "算完整次数", "entries", "counts[id]++", "先遍历完整份名单，才能知道第一行是不是唯一。重名三次仍然不可编辑，不能来回翻转一个布尔值。", fmt.Sprintf("price 出现 %d 次", count))
	d.add("addresses", "按原顺序输出", "counts", "counts[id] == 1", "再次走列表而不是遍历计数表，保留稳定顺序。缺失标识也会被课程编辑器排除。", "可编辑 "+strings.Join(valid, "、"))
}

func (d *example) inheritedExample(mode string) {
	rows := []learn.PriceLayer{{ID: "tea", Price: 15}, {ID: "cake", Price: 20}}
	if mode == "local" {
		rows = append([]learn.PriceLayer{{ID: "tea", Insert: true, Price: 12}}, rows...)
	}
	if mode == "other" {
		rows = rows[1:]
	}
	d.Input = fmt.Sprintf("初始 7，局部记录 %d 条", len(rows))
	hits := 0
	for _, row := range rows {
		if row.ID == "tea" {
			hits++
		}
	}
	value := learn.InheritedPrice("tea", 7, rows)
	d.add("source", "分开两层", "configuration", "func InheritedPrice", "读取时先分清部署层和本层。本层记录里既可能有新插入的商品，也可能只有后来的改价。", d.Input)
	d.add("target", "认准目标行", "inherited", "p.ID != target", "只分析茶的价格。其他商品仍在真实文档里，不能因为它们排在后面就取它们的值。", fmt.Sprintf("茶的记录 %d 条", hits))
	d.add("compose", "还原基底", "composeEntries", "if p.Insert", "临时排除目标的改价记录，保留它加入列表时的值，就能确定恢复默认时应出现的价格。", fmt.Sprintf("恢复到 %d", value))
}

func (d *example) literalpatchExample(mode string) {
	tag := "!!js"
	if mode == "plain" {
		tag = "!!str"
	}
	if mode == "reject" {
		tag = "!other"
	}
	d.Input = tag + " 2 + 3"
	v, symbol, ok := learn.ReadSetting(tag, "2 + 3")
	out := "拒绝读取"
	if ok {
		out = "原样保存文本"
		if symbol {
			out = "原样保存符号"
		}
	}
	d.add("node", "读标签", "parseDocument", "switch tag", "先区分节点类型。我们只想让价格字段换一个值，同一文件中的表达式不参与这次计算。", tag)
	d.add("literal", "保留原文", "customTags", "return text, true, true", "识别为符号也只返回这段字符，不能把原文替换成计算结果。未知标签走拒绝分支。", fmt.Sprintf("读取 %q，符号 %t", v, symbol))
	d.add("write", "恢复节点身份", "__jsExpr", "func ReadSetting", "保存时普通文字要保持普通文字，符号要恢复标记。两者都不应变成数字五。", out)
}

func (d *example) resetpatchExample(mode string) {
	rows := []learn.ConfigLine{{ID: "a", Value: "12"}, {ID: "b", Value: "7"}, {ID: "a", Value: "15"}}
	if mode == "disabled" {
		rows[2].Disabled = true
	}
	if mode == "insert" {
		rows[0].Insert = true
	}
	d.Input = "a 先写 12 后写 15，b 保持 7"
	kept := learn.ClearOverride("a", rows)
	kinds := []string{}
	for _, row := range kept {
		kind := row.ID
		if row.Disabled {
			kind += " 禁用"
		}
		if row.Insert {
			kind += " 初始"
		}
		kinds = append(kinds, kind)
	}
	d.add("address", "限定修改范围", "replaceConfig", "row.ID == id && !row.Insert", "每一行先判断目标和角色。插入负责建立条目，清空覆盖只处理修改配置的行。", d.Input)
	d.add("strip", "先清空值", "isDeepStrictEqual", "row.Value = \"\"", "需要把所有历史改价都撤掉。禁用状态和初次插入都不是价格，仍有单独的语义。", strings.Join(kinds, "、"))
	d.add("remaining", "只删除空壳", "deleteItem", "if !row.Disabled", "没有别的字段才删除整行。实际编辑器还要把这条记录的注释交给后继节点或文档。", fmt.Sprintf("保留 %d 行", len(kept)))
}

func (d *example) ownentryExample(mode string) {
	rows := []learn.PluginLine{{ID: "a", Insert: true}, {ID: "b", Insert: true}, {ID: "a"}}
	target := "a"
	if mode == "inherited" {
		rows = rows[1:]
	}
	if mode == "missing" {
		target = "c"
	}
	d.Input = "申请删除 " + target
	left, ok := learn.RemoveOwned(target, rows)
	verb := "拒绝删除"
	if ok {
		verb = "移除成功"
	}
	d.add("find", "确定当前文档", "insert", "row.ID == id && row.Insert", "只看当前配置是否亲自加入了这一行。上层继承的功能即使能显示出来，也没有本地插入证据。", fmt.Sprintf("当前 %d 行", len(rows)))
	d.add("own", "核对权限来源", "editRow", "if !owned", "曾经改过配置只说明这里拥有一条修改记录，不能由此推断整个插件都归这个文档管理。", fmt.Sprintf("找到插入记录 %t", ok))
	d.add("remove", "一起清除残留", "remove", "row.ID != id", "确认来源后把修改和插入一起移除。插入列表还有别的插件时，列表本身需要继续保留。", fmt.Sprintf("%s，剩 %d 行", verb, len(left)))
}

func (d *example) lockownerExample(mode string) {
	record := "31\n"
	if mode == "partial" {
		record = "31"
	}
	if mode == "self" {
		record = "15\n"
	}
	d.Input = fmt.Sprintf("记录 %q，当前进程 15", record)
	called := false
	allowed := learn.ExpiredOwner(record, 15, func(id int) bool { called = true; return mode == "left" })
	out := "继续等待"
	if allowed {
		out = "可以尝试接管"
	}
	d.add("parse", "检查完整记录", "holderExited", "strings.CutSuffix", "进程号以换行结束。正在写入的短记录即使看起来像一个数字，也不足以决定是否接管。", d.Input)
	d.add("probe", "询问系统", "ESRCH", "return exited(int(pid))", "示例用固定返回值模拟系统探测。记录格式错误或来自自己时，连这次查询都不应该发生。", fmt.Sprintf("发起探测 %t", called))
	d.add("takeover", "保守接管", "takeOverExitedLock", "func ExpiredOwner", "确认退出只是开始。真实实现还需要争取接管文件并重读锁，最后才能清理旧记录。", out)
}

func (d *example) lockreleaseExample(mode string) {
	count := 0
	release := func() { count++ }
	first := learn.ReleaseTicket(release)
	first()
	atFirst := count
	second := learn.ReleaseTicket(release)
	if mode == "again" {
		first()
	}
	if mode == "both" {
		second()
	}
	d.Input = "第一次持锁后正常释放"
	out := fmt.Sprintf("已释放 %d 次", count)
	if mode == "again" && count == 1 {
		out = "新写者仍持锁"
	}
	d.add("own", "获取第一把锁", "exclusive", "func ReleaseTicket", "一次获取对应一个清理函数。真实文件中的两个进程号可能完全相同，单比较数字无法区分两次获取。", d.Input)
	d.add("release", "第一次清理", "withFileLock", "var once sync.Once", "第一次调用后这个获取周期已经结束，新写者必须得到独立的清理状态，不能复用旧标记。", fmt.Sprintf("首次清理累计 %d", atFirst))
	d.add("again", "重放清理", "operation", "once.Do(remove)", "旧函数再次被调用时不再执行删除。只有新函数可以解除自己的锁，回调和资源寿命一一对应。", out)
}

func (d *example) patchguardExample(mode string) {
	effect, current := "15", "12"
	if mode == "overlay" {
		effect = "20"
	}
	if mode == "conflict" {
		current = "18"
	}
	d.Input = "从 12 改为 15"
	file, ok := learn.CheckedEdit("12", "15", effect, current)
	verb := "保留磁盘值 "
	if ok {
		verb = "已保存 "
	}
	d.add("before", "锁内读取", "synchronize", "func CheckedEdit", "取得锁之后重新读取配置。这里用价格表示那一刻的源文件，生产实现再用原始字节复核。", d.Input)
	d.add("compose", "先算实际结果", "readProfilePatches", "proposed != effective", "把候选值放回完整覆盖顺序并试算。即使本层写成十五，更高层也可能使应用一直看到二十。", "试算结果 "+effect)
	d.add("confirm", "再看磁盘", "effective", "before != current", "原版检查最终生效值，课程另加了一次原文件比较。锁外改动已经出现时，保留最新文件。", verb+file)
}

func (d *example) reactivateExample(mode string) {
	observed := "15"
	if mode == "changed" {
		observed = "18"
	}
	activated := mode == "ok"
	file, live, status := learn.PublishChange("12", "15", observed, activated, mode != "broken")
	d.Input = "原价 12，候选 15"
	d.add("save", "保存原文", "commit", "func PublishChange", "准备修改时除新值之外还要保存上一版原文。把旧数据重新序列化往往无法恢复原来的注释与格式。", d.Input)
	d.add("activate", "检验启用", "writeFileAtomic", "if activated", "这里用布尔值表示新配置能否启用。实际判断来自协调服务，原子替换文件只能保证写入完整。", fmt.Sprintf("启用 %t，复读 %s", activated, observed))
	d.add("recover", "确认恢复结果", "reconcile", "if !restored", "启用失败先复查候选是否仍在，然后尝试恢复。内存一栏显示最后确认的视图，恢复失败仍需单独报告。", fmt.Sprintf("文件 %s，内存 %s，%s", file, live, status))
}

func (d *example) savedefaultExample(mode string) {
	raw := map[string]string{"provider": "api", "model": "tea", "description": "茶叶"}
	if mode == "off" {
		raw["reasoningEffort"] = "off"
	}
	if mode == "empty" {
		raw["reasoningEffort"] = ""
	}
	d.Input = "api/tea，含说明文字"
	_, sent := raw["reasoningEffort"]
	v, ok := learn.CopySelection(raw)
	out := "拒绝选择"
	if ok {
		out = fmt.Sprintf("保存 %d 个字段", len(v))
	}
	d.add("identity", "先选身份", "selection", "next[\"provider\"]", "需要记住是哪一家服务的哪个模型。目录描述只在展示时使用，不能把整条目录对象复制到配置。", d.Input)
	d.add("effort", "区分三种状态", "currentSelection", "value, present := next", "用 Go 的双返回值区分未指定和显式空字符串。关闭思考另有明确的取值 off。", fmt.Sprintf("传了强度 %t，值 %q", sent, raw["reasoningEffort"]))
	d.add("copy", "生成新对象", "saveSelection", "return out, true", "从本次选择重新构造结果，省略的强度不会被上一次保存的明确取值污染，输入也不被修改。", out)
}

func (d *example) saveticketExample(mode string) {
	d.Input = "先提交 a，再提交 b"
	last := "old"
	out, anySaved := learn.QueueSave([]string{"a", "b"}, func(id string) bool {
		ok := mode == "ok" || mode == "first" && id == "b" || mode == "last" && id == "a"
		if ok {
			last = id
		}
		return ok
	})
	d.add("order", "按提交顺序排队", "saves", "for _, name := range order", "小练习用循环固定顺序。真实服务要在启动协程前登记前驱，不能让抢到 CPU 的顺序决定配置。", d.Input)
	d.add("results", "逐项接收错误", "saved", "results = append(results, ok)", "第一项失败时第二项依然可以开始。回给各调用方的结果与队列是否还能继续是两个问题。", fmt.Sprintf("每项结果 %v，至少一次写入 %t", out, anySaved))
	d.add("durable", "查看最后成功项", "saveSelection", "return results, saved", "默认值只由完成的写入改变。如果两次保存都失败，本会话仍能使用自己的选择，磁盘保留旧值。", "最终默认 "+last)
}

func (d *example) pickerExample(mode string) {
	sizes := map[string]int{"api": 2, "account": -1}
	if mode == "empty" {
		sizes["account"] = 0
	}
	if mode == "both" {
		sizes["account"] = 1
	}
	order := []string{"api", "account"}
	d.Input = fmt.Sprintf("目录条目数 %d 和 %d", sizes["api"], sizes["account"])
	visible, failed := learn.PickerGroups(order, sizes)
	listed := strings.Join(failed, "、")
	if listed == "" {
		listed = "无"
	}
	d.add("query", "查询注册顺序", "modelCatalog", "func PickerGroups", "菜单查询不依赖会话。先记下宿主注册了哪些提供方，再独立访问各自的公开目录。", strings.Join(order, " → "))
	d.add("status", "分别看结果", "buildModelCatalog", "n, ok := sizes[id]", "本例用负数模拟一项查询失败，零表示查询成功但没有可选项。两个状态都没有可显示的模型。", d.Input)
	d.add("group", "组装菜单", "routableProviders", "return visible, failures", "只展示非空的成功组。空表无须提示异常，单方故障也不应影响仍可正常使用的模型。", "可选 "+strings.Join(visible, "、")+"，失败 "+listed)
}

func (d *example) loginmodelExample(mode string) {
	saved := learn.LoginModel{Provider: "api", Model: "shop", Effort: "off"}
	if mode == "saved" {
		saved.Provider = "account"
	}
	models := []learn.LoginModel{{Provider: "account", Model: "fast", Effort: "low"}, {Provider: "account", Model: "shop", Effort: "high"}}
	if mode == "none" {
		models = nil
	}
	d.Input = saved.Provider + "/" + saved.Model + " " + saved.Effort
	selected, action := learn.LoginSelection(mode == "api", saved, models)
	out := action
	if action != "无可用模型" {
		out += " " + selected.Provider + "/" + selected.Model + " " + selected.Effort
	}
	d.add("configured", "先查配置事实", "hasProviderApiKey", "if configured", "只需要非账户提供方是否已配置这个事实。若已有 API 配置，即使账户目录可用也不自动接管。", fmt.Sprintf("已配置 API %t", mode == "api"))
	d.add("saved", "与旧选择比较", "initializeDefaultModel", "m.Provider == saved.Provider", "模型名相同也要比较提供方。旧账户模型若仍在列表，优先保留当初手工指定的推理强度。", fmt.Sprintf("原选择 %s，候选 %d 项", d.Input, len(models)))
	d.add("first", "有必要才保存", "saveSelection", "return models[0], \"保存\"", "目录为空时不能臆造默认值。有候选且原值不再合适时，按提供方返回顺序取第一项。", out)
}

func (d *example) choicerouteExample(mode string) {
	menu := []learn.MenuModel{{Provider: "api", ID: "shop", Efforts: []string{"off"}}, {Provider: "account", ID: "shop", Efforts: []string{"low", "high"}}}
	owner, id, effort := "account", "shop", "high"
	if mode == "other" {
		owner = "api"
	}
	if mode == "retired" {
		id = "old"
	}
	if mode == "implicit" {
		owner = "api"
		effort = ""
	}
	d.Input = owner + "/" + id
	out := "拒绝选择"
	if learn.ValidateChoice(menu, owner, id, effort) {
		out = "接纳选择"
	}
	d.add("locate", "按二元组定位", "modelAvailable", "row.Provider != provider", "对照提供方和模型两个字段。即使两项的短名字恰巧相同，它们也可以绑定完全不同的凭据来源。", d.Input)
	d.add("listed", "检查展示资格", "requireModel", "row.ID != id", "主动选择时先确认目录中存在准确的目标。已下架的名称可能仍要用于读取历史，这两个入口需要分开。", fmt.Sprintf("本次要求强度 %q", effort))
	d.add("resolve", "解析调用参数", "resolveCallConfig", "slices.Contains(row.Efforts, effort)", "省略时由适配器决定默认强度，显式值必须由当前这一项支持。校验完成之后才产生选择事件。", out)
}

func (d *example) nextadapterExample(mode string) {
	d.Input = "模型 a 已发出第一个请求"
	active, waiting := learn.StepChoice("a", "", "b", false)
	if mode == "last" {
		active, waiting = learn.StepChoice(active, waiting, "c", false)
	}
	before := waiting
	if mode != "during" {
		active, waiting = learn.StepChoice(active, waiting, "", true)
	}
	if waiting == "" {
		waiting = "无"
	}
	d.add("event", "接纳新选择", "select", "waiting = chosen", "选择一到就可以记录，尽管第一步请求还在进行。连续切换两次时，下一次调用只需要最后的选择。", "等待使用 "+before)
	d.add("boundary", "等待步骤边界", "preStep", "if begin && waiting != \"\"", "原版在准备每一步时读取选择。试着停在请求进行中，再进入下一步，对比正在执行的模型。", fmt.Sprintf("开始新步骤 %t", mode != "during"))
	d.add("consume", "固定当前快照", "modelSelection", "waiting = \"\"", "接管后本步的所有尝试共用一份适配器。运行时还通过匹配的请求头来确认持久化选择已被使用。", "执行 "+active+"，等待 "+waiting)
}

func (d *example) choicereplayExample(mode string) {
	d.Input = "当前默认 c"
	waiting, used := "b", "a"
	if mode != "pending" {
		waiting = ""
	}
	if mode == "empty" || mode == "fresh" {
		used = ""
	}
	resume := mode != "fresh"
	model := learn.ReopenChoice(resume, waiting, used, "c")
	d.add("fallback", "定位宿主默认值", "agentOptions", "return fallback", "默认值属于宿主，可能在另一个会话中刚刚保存。新建时读取它，打开旧会话还要先恢复已有记录。", d.Input)
	d.add("history", "回放两个位置", "modelSelectionProjectionDefinition", "if waiting != \"\"", "最后一次实际请求使用的模型与等待使用的选择可以同时存在。只记录最后一次请求会丢失切换意图。", fmt.Sprintf("已用 %q，待用 %q", used, waiting))
	d.add("use", "确定下一次调用", "current", "func ReopenChoice", "重开时先找未消费的选择，再查最近的请求。没有任何会话记录时才轮到部署默认值。", "使用 "+model)
}

func (d *example) answerrouteExample(mode string) {
	answered := learn.ReplyRoute{Provider: "account", Model: "shop"}
	header := learn.ReplyRoute{Provider: "api", Model: "shop"}
	fallback := learn.ReplyRoute{Provider: "api", Model: "tea"}
	if mode != "answered" {
		answered.Provider = ""
	}
	if mode != "partial" && mode != "answered" {
		answered.Model = ""
	}
	if mode == "fallback" {
		header = learn.ReplyRoute{}
	}
	d.Input = "后备 api/tea"
	picked := learn.SummaryProvider(answered, header, fallback)
	text := func(r learn.ReplyRoute) string {
		if r.Model == "" {
			return "无"
		}
		return r.Provider + "/" + r.Model
	}
	d.add("answer", "先找已有回答", "answeredRouteProjectionDefinition", "return answered", "回答的来源说明谁实际处理过这段历史。请求失败没有生成回答时，不应覆盖上一次的成功记录。", "回答 "+text(answered))
	d.add("header", "再找请求头", "conversationTarget", "return header", "从未回答过时，最后一份完整的请求头仍然比新选择更能说明旧历史的来源。缺失字段不能跨记录拼接。", "请求 "+text(header)+"，"+d.Input)
	d.add("summary", "单独选摘要模型", "switchedHeader", "return fallback", "摘要用历史路由，压力检查关注目标窗口。即使两个模型名称相同，也应当从自己的提供方取得适配器。", "摘要 "+text(picked))
}
