package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) presetsExample(mode string) error {
	modes := map[string][]string{
		"presetshape":   {"nested", "outer", "valid"},
		"presetstate":   {"closed", "condition", "child", "open"},
		"presetlabel":   {"translated", "custom", "unknown"},
		"presetorder":   {"zero", "tie", "missing", "both"},
		"presetchoice":  {"explicit", "personal", "gone", "none"},
		"presetservice": {"local", "shared", "duplicate"},
		"presetready":   {"reverse", "cycle", "missing"},
		"presetlease":   {"live", "missing", "broken"},
		"presetretire":  {"last", "active", "busy", "again"},
		"presetchild":   {"child", "root", "lost"},
		"presetevent":   {"two", "noise", "one"},
		"presetswitch":  {"change", "same", "started", "unsaved"},
		"presetview":    {"group", "leaf", "unknown"},
		"presettools":   {"some", "none", "extra", "duplicate"},
		"presetprompt":  {"spawn", "fork", "all", "provider"},
		"presetresume":  {"log", "header", "old", "bad"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown presets mode")
	}
	switch d.Sample {
	case "presetshape":
		d.presetshapeExample(mode)
	case "presetstate":
		d.presetstateExample(mode)
	case "presetlabel":
		d.presetlabelExample(mode)
	case "presetorder":
		d.presetorderExample(mode)
	case "presetchoice":
		d.presetchoiceExample(mode)
	case "presetservice":
		d.presetserviceExample(mode)
	case "presetready":
		d.presetreadyExample(mode)
	case "presetlease":
		d.presetleaseExample(mode)
	case "presetretire":
		d.presetretireExample(mode)
	case "presetchild":
		d.presetchildExample(mode)
	case "presetevent":
		d.preseteventExample(mode)
	case "presetswitch":
		d.presetswitchExample(mode)
	case "presetview":
		d.presetviewExample(mode)
	case "presettools":
		d.presettoolsExample(mode)
	case "presetprompt":
		d.presetpromptExample(mode)
	case "presetresume":
		d.presetresumeExample(mode)
	}
	return nil
}

func (d *example) presetshapeExample(mode string) {
	leaf := learn.PresetRow{Name: "stock"}
	second := leaf
	if mode == "nested" {
		second.Name = ""
	}
	group := learn.PresetRow{Name: "group", Group: []learn.PresetRow{leaf, second}}
	if mode == "outer" {
		group.Name = ""
	}
	d.Input = "两行，第二行又有两个插件"
	failure := learn.BrokenPresetRow([]learn.PresetRow{leaf, group})
	out := failure
	if out == "" {
		out = "结构通过"
	}
	d.add("shape", "先画出两层", "PresetDefinition", "Group []PresetRow", "一条预设下面可以同时放普通插件和插件组。先分清组的名字与组内插件自己的名字。", d.Input)
	d.add("locate", "检查外层名字", "entryListProblem", "row.Name ==", "列表下标从零开始，报告给读者的行号从一开始。外层行错误时无需再钻进它的子组。", fmt.Sprintf("外层第二行有名称 %t", group.Name != ""))
	d.add("recurse", "带着行号返回", "nested", "inner := BrokenPresetRow", "递归返回子路径时补上父行号，就能区分外层的第二行和第二组里的第二行。", out)
}

func (d *example) presetstateExample(mode string) {
	parent := "开"
	if mode == "closed" {
		parent = "关"
	}
	if mode == "child" {
		parent = "待定"
	}
	disabled := mode == "child"
	cond := mode == "condition" || mode == "closed"
	d.Input = "父组" + parent
	out := learn.PresetEnabled(parent, disabled, cond)
	d.add("own", "先读本行开关", "disabledContribution", "condition bool", "插件声明有时需要宿主判定条件。无法判定时记录这个事实，不凭猜测启用工具。", fmt.Sprintf("有未决条件 %t", cond))
	d.add("stop", "明确关闭优先", "combineDisabled", "|| disabled", "父组关闭会影响所有子孙。子项明确关闭也不能被父组尚未求值的条件冲掉。", d.Input+fmt.Sprintf("，子项关闭 %t", disabled))
	d.add("merge", "写入清单", "flattenRows", "|| condition", "返回的是启用状态。原版在递归时使用禁用标记，输出到清单时才翻转方向。", out)
}

func (d *example) presetlabelExample(mode string) {
	id := "minimal"
	if mode == "unknown" {
		id = "store"
	}
	name := ""
	if mode == "custom" {
		name = "盘点"
	}
	labels := map[string]string{"minimal": "精简"}
	d.Input = "预设编号 " + id
	out := learn.PresetLabel(id, name, labels)
	d.add("key", "固定查找编号", "BUILT_IN_PRESET_KEYS", "translations map[string]string", "事件保存稳定编号，翻译词典只能影响屏幕上的文案。换语言后仍应能打开原来的记录。", d.Input)
	d.add("given", "先保留作者命名", "isBuiltInPreset", "name != \"\"", "内置名称也能被作者覆盖。先判断是否提供标题，能避免覆盖使用者起的名字。", fmt.Sprintf("提供名称 %t", name != ""))
	d.add("show", "最后再找翻译", "presetDisplayText", "title := translations[id]", "有翻译就使用翻译，缺翻译时展示编号，不能让一个合法条目变成没有文字的空行。", out)
}

func (d *example) presetorderExample(mode string) {
	a, b := 0, 1
	x, y := learn.PresetOption{ID: "store", Order: &a}, learn.PresetOption{ID: "gift", Order: &b}
	if mode == "tie" {
		b = 0
	}
	if mode == "missing" || mode == "both" {
		y.Order = nil
	}
	if mode == "both" {
		x.Order = nil
	}
	label := func(v *int) string {
		if v == nil {
			return "未填"
		}
		return fmt.Sprint(*v)
	}
	d.Input = fmt.Sprintf("store %s，gift %s", label(x.Order), label(y.Order))
	out := "gift 在前"
	if learn.PresetBefore(x, y) {
		out = "store 在前"
	}
	d.add("items", "取出候选条目", "diagnostic", "Order *int", "诊断和排序有不同职责。这里仅比较两个候选的顺序，空指针能准确表达没有填写。", d.Input)
	d.add("weight", "先比较有值的项", "list", "*a.Order < *b.Order", "两个指针都有值时才能比较数字，显式零有排序意义，不能当作未指定。", fmt.Sprintf("都有数字 %t", x.Order != nil && y.Order != nil))
	d.add("tie", "最后才比较编号", "remoteExportList", "a.ID < b.ID", "同号或都未填写时再比较编号。默认项独立标注，不跟着第一行变化。", out)
}

func (d *example) presetchoiceExample(mode string) {
	explicit, personal, deployed := "store", "gift", "store"
	if mode == "personal" {
		explicit = ""
	}
	if mode == "gone" {
		explicit = "old"
	}
	if mode == "none" {
		explicit, personal, deployed = "", "", ""
	}
	d.Input = fmt.Sprintf("明确 %q，个人 %q，部署 %q", explicit, personal, deployed)
	out := learn.ResolvePresetID(explicit, personal, deployed, []string{"store", "gift"})
	d.add("defaults", "区分两个默认值", "defaultId", "explicit, personal, deployed string", "个人选择只覆盖部署提供的缺省值。清空个人设置以后仍可以回到安装时的配置。", d.Input)
	d.add("source", "跳过空来源", "requested", "id == \"\"", "空来源没有提供决定。只要读到一个非空编号，就要按这个编号完成后面的检查。", fmt.Sprintf("显式输入存在 %t", explicit != ""))
	d.add("lookup", "查一次目录", "resolve", "slices.Contains(known, id)", "明确点名一个已经下架的预设时，静默改成另一个可能开放错误的权限。", out)
}

func (d *example) presetserviceExample(mode string) {
	services := map[string]string{}
	if mode == "duplicate" {
		services["stock"] = "3"
	}
	isolated := mode != "shared"
	d.Input = fmt.Sprintf("申请 stock，隔离 %t", isolated)
	before := len(services)
	added := learn.AddService(services, "stock", "7", isolated)
	out := "拒绝挂入"
	if added {
		out = "挂入 " + services["stock"]
	} else if before != 0 {
		out = "保留 " + services["stock"]
	}
	d.add("owner", "确定服务归属", "leakedServices", "!isolated || local == nil", "两个预设可以各有一份库存。先验证新服务只属于当前作用域，避免其他会话也能读到。", d.Input)
	d.add("occupied", "再检查本地重名", "serviceForMount", "exists := local[key]", "只查询当前局部字典。用第二个返回值判断键是否存在，空字符串也算已经占用。", fmt.Sprintf("已有 %d 个服务", before))
	d.add("insert", "验证后发布", "mountPreset", "local[key] = value", "两个检查都通过才写入。失败时仍然要让原有服务的消费者看到原来的值。", out)
}

func (d *example) presetreadyExample(mode string) {
	rows := []learn.PresetPlugin{{Name: "bill", Needs: "price"}, {Name: "price", Needs: "stock"}, {Name: "stock"}}
	if mode == "cycle" {
		rows[1].Needs = "bill"
		rows = rows[:2]
	}
	if mode == "missing" {
		rows[1].Needs = "absent"
	}
	d.Input = fmt.Sprintf("声明 %d 行，账单排在价格之前", len(rows))
	order, ok := learn.MountPasses(rows)
	out := strings.Join(order, " → ")
	if !ok {
		if len(order) == 0 {
			out = "无法启动"
		} else {
			out = "回收 " + strings.Join(order, "、")
		}
	}
	d.add("load", "先接受全部声明", "activate", "ready := map[string]bool", "空依赖表示插件可以直接启动。不要在刚读到账单时就把后声明的价格服务判断成不存在。", d.Input)
	d.add("hold", "缺少服务就等待", "auditRows", "waiting = append(waiting, row)", "每次启动都让后续插件多一个可用服务。没有满足条件的插件保留到下一轮检查。", fmt.Sprintf("已经挂入 %d 行", len(order)))
	d.add("finish", "无进展时结束", "diagnostic", "len(waiting) == len(rows)", "这一轮没有任何插件能启动时，多跑一轮也不会改变结果。失败要反向释放已经挂载的内容。", out)
}

func (d *example) presetleaseExample(mode string) {
	exists, broken := mode != "missing", mode == "broken"
	d.Input = fmt.Sprintf("现有 2 份引用，找到定义 %t", exists)
	n, ok := learn.PinPreset(2, exists, broken)
	out := fmt.Sprintf("拒绝，引用仍为 %d", n)
	if ok {
		out = fmt.Sprintf("引用变为 %d", n)
	}
	d.add("definition", "找到候选版本", "retain", "exists, broken bool", "列表可见只能说明有一条声明。要让新代理使用它，还须确认指定版本已经完成激活。", d.Input)
	d.add("diagnose", "拒绝有故障的项", "mount", "!exists || broken", "失败不能留下额外的引用。否则将来卸载时会一直等一个从未创建的使用者。", fmt.Sprintf("诊断有故障 %t", broken))
	d.add("lease", "为使用者留一份", "acquireScope", "return refs + 1, true", "真正拿到引用以后才能借用该版本。持有者离开时只需要归还自己取得的那一份。", out)
}

func (d *example) presetretireExample(mode string) {
	retired, registered := mode != "active", mode != "again"
	refs := 0
	if mode == "busy" {
		refs = 1
	}
	d.Input = fmt.Sprintf("已退役 %t，仍在索引 %t", retired, registered)
	out := "保留实例"
	if learn.CollectPreset(retired, refs, registered) {
		out = "回收一次"
	} else if !registered {
		out = "无需重复回收"
	}
	d.add("unlist", "先从菜单下架", "unregister", "if !retired", "代理仍可能持有下架前的版本。退役只关闭新增入口，不能强行清空在用的对象。", d.Input)
	d.add("owners", "等最后一份归还", "join", "if refs > 0", "每个绑定都拥有一份引用，离开的代理归还后再检查剩余使用者，次序并不固定。", fmt.Sprintf("尚有 %d 份", refs))
	d.add("dispose", "摘掉索引再释放", "collect", "return registered", "课程把是否仍在索引里作为领取清理动作的最后条件。清理回调会在离开互斥区以后执行。", out)
}

func (d *example) presetchildExample(mode string) {
	parent := 1
	if mode == "lost" {
		parent = 0
	}
	child := mode != "root"
	d.Input = fmt.Sprintf("父版本 %d，同名最新版本 2", parent)
	version := learn.InheritPreset(parent, 2, child)
	out := fmt.Sprintf("使用第 %d 版", version)
	if version == 0 {
		out = "拒绝继承"
	}
	d.add("parent", "查父代理持有的键", "generationFor", "parent, latest int", "注册名可以再次使用，版本键却不同。在旧会话里沿绑定查到的仍是上一次挂载。", d.Input)
	d.add("path", "决定是否继承", "composeFrom", "if child", "新的独立代理查当前目录。子代理要沿父链保留旧工具，避免同一任务的能力中途变化。", fmt.Sprintf("需要父绑定 %t", child))
	d.add("pin", "独立持有引用", "join", "return parent", "父绑定失效要明确报错。真正加入一个版本后子代理有自己的租约，父代理离开也能继续。", out)
}

func (d *example) preseteventExample(mode string) {
	events := []learn.PresetEvent{{Kind: "note", ID: "other"}}
	if mode != "noise" {
		events = append(events, learn.PresetEvent{Kind: "selected", ID: "gift"})
	}
	if mode == "two" {
		events = append(events, learn.PresetEvent{Kind: "note", ID: "skip"}, learn.PresetEvent{Kind: "selected", ID: "fruit"})
	}
	d.Input = fmt.Sprintf("会话头 store，后续 %d 条", len(events))
	out := learn.FoldPreset("store", events)
	d.add("schema", "声明单值投影", "agentPresetSchema", "type PresetEvent struct", "把很多条事件归成一个当前值。这里只需要读取类型与预设编号，不必还原每次模型调用。", d.Input)
	d.add("initial", "以创建值开头", "init", "current := header", "会话开始时选的编号只作为回放起点。普通事件即使带着相似的字段也无权切换预设。", "只看第一条后为 "+learn.FoldPreset("store", events[:1]))
	d.add("apply", "按记录顺序更新", "apply", "e.Kind == \"selected\"", "最后一次有效选择决定当前值，过程中无需改变头部，也不会从最新部署配置猜测旧值。", out)
}

func (d *example) presetswitchExample(mode string) {
	started, same, saved := mode == "started", mode != "change", mode != "unsaved"
	d.Input = fmt.Sprintf("回合已开始 %t", started)
	out := learn.CanSwitchPreset(started, same, saved)
	d.add("boundary", "轮到自己时检查", "select", "if started", "排队等待时第一条用户消息可能已经到达。把检查放进串行操作里才能守住回合边界。", d.Input)
	d.add("equal", "版本和投影都相同", "generationFor", "sameVersion && saved", "上一项即使同名也可能已经换版。只有当前绑定和已保存记录都一致才可以省掉写入。", fmt.Sprintf("同版本 %t，记录一致 %t", same, saved))
	d.add("next", "把结果交还调用者", "guard", "return \"写入\"", "这一步只判断要做什么。真实实现还要保证保存失败时不会阻塞下一次有效的选择。", out)
}

func (d *example) presetviewExample(mode string) {
	row := map[string]any{"name": "stock", "config": "memo"}
	if mode == "group" {
		row = map[string]any{"group": true, "config": []map[string]any{row}}
	}
	if mode == "unknown" {
		row = map[string]any{"newField": "note"}
	}
	d.Input = fmt.Sprintf("原始字段数 %d", len(row))
	view := learn.PublicPresetRow(row)
	out := "没有可展示字段"
	if name, ok := view["name"].(string); ok {
		out = "仅挂出 " + name
	}
	if rows, ok := view["config"].([]map[string]any); ok && len(rows) == 1 && len(rows[0]) == 1 && rows[0]["name"] == "stock" {
		out = "仅保留货架结构"
	}
	d.add("private", "区分内部和外部读者", "readDocument", "out := map[string]any{}", "作者查看原稿时需要参数，外部浏览只需知道结构。先建立空对象可以避免默认暴露未来新增的字段。", d.Input)
	d.add("allow", "只取明确允许的键", "stringifyEntryYaml", "\"id\", \"name\"", "需要字符串的地方遇到对象直接略过，否则嵌入的参数仍可能从一个看似无害的字段传出去。", fmt.Sprintf("公开字段数 %d", len(view)))
	d.add("nested", "进入分组重新筛选", "compositionInventory", "PublicPresetRow(child)", "分组配置是一组子声明，每一层重建。到达普通插件就停止，参数和未声明字段留在本地。", out)
}

func (d *example) presettoolsExample(mode string) {
	host := []string{"read", "write", "todo"}
	wanted := []string{"todo", "read"}
	if mode == "none" {
		wanted = nil
	}
	if mode == "extra" {
		wanted = []string{"bash"}
	}
	if mode == "duplicate" {
		wanted = []string{"read", "read"}
	}
	d.Input = "宿主 " + strings.Join(host, "、")
	tools := learn.NarrowPresetTools(host, wanted)
	out := strings.Join(tools, "、")
	if len(tools) == 0 {
		out = "无工具"
	}
	d.add("scope", "先限定宿主", "selectRoot", "range host", "预设不能安装工具。先从当前会话确实具备的能力出发，记录宿主已经决定的顺序。", d.Input)
	d.add("offer", "只列交集", "getAll", "slices.Contains(wanted, name)", "预设中的名称只影响选择，不能越过宿主，也不能因为同一项重复出现就注册两次。", fmt.Sprintf("预设列出 %d 个名称", len(wanted)))
	d.add("call", "执行也从这张表取", "get", "visible = append(visible, name)", "把筛选后的注册表同时用于名称查询和模型目录。模型猜中一个隐藏名称也不会产生副作用。", out)
}

func (d *example) presetpromptExample(mode string) {
	tools := []string{"subagent"}
	if mode == "fork" {
		tools = []string{"subagent_fork"}
	}
	if mode == "all" {
		tools = append(tools, "subagent_fork")
	}
	if mode == "provider" {
		tools = []string{"spawn"}
	}
	d.Input = "配置给出的名字 " + strings.Join(tools, "、")
	out := learn.PresetDelegates(tools)
	if out == "" {
		out = "移除说明"
	}
	d.add("alias", "查模型使用的名称", "toolName", "tools []string", "提供方负责启动动作，模型使用注册后的名字。把两种名称混在一起会丢失已开放的能力。", d.Input)
	d.add("members", "判断同组哪些可用", "DELEGATION_SECTION", "\"subagent\", \"subagent_fork\"", "多个工具可以贡献同一段说明。应对每个成员单独求交集，不能只按说明段的名字判断。", fmt.Sprintf("候选 %d 个", len(tools)))
	d.add("guide", "重算整段提示", "available", "strings.Join(choices", "用实际可用的成员重新生成列表，没有任何成员就撤掉说明，避免推荐一项不能执行的操作。", out)
}

func (d *example) presetresumeExample(mode string) {
	header := "store"
	var events []string
	if mode == "log" {
		events = []string{"gift"}
	}
	if mode == "old" {
		header = ""
	}
	if mode == "bad" {
		events = []string{"", "gift"}
	}
	d.Input = fmt.Sprintf("创建 %q，部署默认 new", header)
	out, err := learn.RecoverPreset(header, "new", events)
	if err != nil {
		out = "停止恢复"
	}
	d.add("observe", "读出会话自己的记录", "presetForObservation", "id := header", "重启时先处理会话记录。把当前默认直接作为结果会改变过去选择的工具和角色。", d.Input)
	d.add("choose", "损坏和缺失分开", "composeAgent", "next == \"\"", "早期会话没有预设可以走兼容路径。已声明切换却丢失目标编号则不应继续装载。", fmt.Sprintf("收到 %d 条选择", len(events)))
	d.add("resume", "确认后重新挂载", "resume", "id = fallback", "只有回放后仍未选择的会话才使用当前默认。运行时按编号再次获取作用域，不复用旧进程指针。", out)
}
