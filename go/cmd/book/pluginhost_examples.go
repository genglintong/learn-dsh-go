package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) pluginhostExample(mode string) error {
	modes := map[string][]string{
		"bundlecatalog": {"mixed", "stale", "shipped"},
		"bundlerows":    {"late", "repeat", "owned"},
		"patchaddress":  {"ok", "dup", "protect", "other"},
		"togglepatch":   {"trim", "keep", "new", "same"},
		"hostplatform":  {"wsl", "linux", "direct"},
		"releasewindow": {"preview", "stable", "old"},
		"pluginengine":  {"engine", "peers", "other"},
		"exactpair":     {"scope", "floating", "short"},
		"policyhealth":  {"mixed", "valid", "broken"},
		"grantversion":  {"add", "wrong", "remove", "risk"},
		"selectbundle":  {"off", "on", "core", "new"},
		"applychange":   {"after", "before", "cold", "hot"},
		"stopprofile":   {"started", "used", "free"},
		"operationname": {"pkg", "local", "bad"},
		"pluginrequest": {"off", "missing", "closed", "on"},
		"pluginround":   {"twice", "history", "fresh"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown pluginhost mode")
	}
	switch d.Sample {
	case "bundlecatalog":
		d.bundlecatalogExample(mode)
	case "bundlerows":
		d.bundlerowsExample(mode)
	case "patchaddress":
		d.patchaddressExample(mode)
	case "togglepatch":
		d.togglepatchExample(mode)
	case "hostplatform":
		d.hostplatformExample(mode)
	case "releasewindow":
		d.releasewindowExample(mode)
	case "pluginengine":
		d.pluginengineExample(mode)
	case "exactpair":
		d.exactpairExample(mode)
	case "policyhealth":
		d.policyhealthExample(mode)
	case "grantversion":
		d.grantversionExample(mode)
	case "selectbundle":
		d.selectbundleExample(mode)
	case "applychange":
		d.applychangeExample(mode)
	case "stopprofile":
		d.stopprofileExample(mode)
	case "operationname":
		d.operationnameExample(mode)
	case "pluginrequest":
		d.pluginrequestExample(mode)
	case "pluginround":
		d.pluginroundExample(mode)
	}
	return nil
}

func (d *example) bundlecatalogExample(mode string) {
	selected, installed, shipped := []string{"core", "extra"}, []string{"extra", "stock"}, []string{"core", "stock"}
	if mode != "mixed" {
		selected = nil
		installed = nil
		shipped = []string{"stock"}
	}
	if mode == "stale" {
		selected = []string{"old"}
	}
	d.Input = fmt.Sprintf("选中 %v，依赖 %v，随附 %v", selected, installed, shipped)
	names := learn.CatalogOrder(selected, installed, shipped)
	d.add("input", "读出三个来源", "readBundles", "range [][]string", "库存包可能随程序发货，用户不必亲自安装。先把各处的名称原样取出，保留原有顺序。", d.Input)
	d.add("seen", "检查是否重复", "installed", "if seen[name]", "找出在多个来源出现的名字。只对展示顺序去重，原来各列的状态仍然各自保留。", fmt.Sprintf("输入 %d 项，保留 %d 项", len(selected)+len(installed)+len(shipped), len(names)))
	d.add("result", "列出待检查名称", "removable", "return names", "选中过的旧包也有资格出现在诊断表里，后面还要单独检查是否存在、能否移除。", strings.Join(names, " → "))
}

func (d *example) bundlerowsExample(mode string) {
	lines := []learn.PatchLine{{ID: "stock"}, {ID: "stock", Insert: true}, {ID: "base"}}
	if mode == "repeat" {
		lines = append(lines, learn.PatchLine{ID: "base"})
	} else if mode == "owned" {
		lines = lines[:2]
	}
	d.Input = fmt.Sprintf("按顺序读取 %d 条补丁，第二条插入 stock", len(lines))
	foreign := learn.ForeignRows(lines)
	out := strings.Join(foreign, "，")
	if out == "" {
		out = "无"
	}
	d.add("read", "打开包内的补丁", "declaredRows", "known := map", "先保证几条补丁属于同一个包。不同包里相同的编号，不能用来证明这一项也是我的声明。", d.Input)
	d.add("declare", "先收集全部声明", "flatten", "if line.Insert {", "第一条虽然只修改库存，第二条却亲自插入了库存行。先扫完所有插入项，归属才确定。", "本包声明了 stock")
	d.add("other", "列出改过的外部行", "overrides", "if line.Insert || known", "再读其他补丁，排除本包声明过的编号。第一次见到外部编号后立刻标记，以免重复展示。", out)
}

func (d *example) patchaddressExample(mode string) {
	count := 1
	if mode == "dup" {
		count = 2
	}
	direct := mode != "other"
	guard := mode == "protect"
	d.Input = fmt.Sprintf("候选 %d 行，直接子项 %t，受保护 %t", count, direct, guard)
	out := learn.PatchPermission(guard, count, true, direct)
	d.add("find", "从运行条目找候选行", "listPlugins", "count != 1", "实际条目带着运行编号，写回时用的是局部编号。先看能否只靠局部编号找到唯一的目标。", fmt.Sprintf("候选数量 %d", count))
	d.add("guard", "保护控制入口", "PROTECTED_PLUGINS", "if protected", "如果把管理器自身关掉，即使能准确找到对应的行，也很难再通过这个入口恢复。", fmt.Sprintf("管理保护 %t", guard))
	d.add("allow", "确定能否发放地址", "readOnlyReason", "return \"允许\"", "局部编号、模块名和父容器需要同时匹配。只读条目保留在列表里，但不会收到补丁地址。", out)
}

func (d *example) togglepatchExample(mode string) {
	has := mode != "new"
	only := mode != "keep"
	desired := mode != "same"
	current := !has
	d.Input = fmt.Sprintf("默认开，现有覆盖 %t，只有开关 %t", has, only)
	if mode == "new" {
		desired = false
	}
	out := learn.SwitchAction(true, has, only, current, desired)
	d.add("read", "分清默认与覆盖", "writePluginEnabled", "func SwitchAction", "先看文件中是否有用户写入的覆盖。这个例子底层默认启用，有覆盖时它将功能关掉。", d.Input)
	d.add("hit", "定位要改的开关", "target", "if hasOverride {", "从后往前找到最后一项，若这一项还设置了价格，即使最终想启用，也要把其他内容保留下来。", fmt.Sprintf("命中 %t，当前启用 %t", has, current))
	d.add("try", "移除后试算", "implied", "inherited == desired", "临时拿走覆盖后，底层结果能否满足要求决定它有无必要。试算本身不修改用户的文件。", fmt.Sprintf("去掉后启用，期望启用 %t", desired))
	d.add("save", "选最小修改", "onlySwitch", "onlySwitch &&", "能删掉纯开关时，让以后的默认值继续生效。需要保留其他字段时只改动禁用标志。", out)
}

func (d *example) hostplatformExample(mode string) {
	allowed := []string{"wsl"}
	if mode == "direct" {
		allowed = []string{"linux"}
	}
	wsl := mode == "wsl"
	d.Input = fmt.Sprintf("Linux，WSL 环境 %t，可用 %v", wsl, allowed)
	out := "不支持"
	if learn.HostSupports("linux", wsl, allowed) {
		out = "支持"
	}
	d.add("name", "把平台名对齐", "NODE_PLATFORMS", "func HostSupports", "Go 和 Node 对部分平台采用不同写法，运行时应先把宿主事实转成清单约定的词汇。", d.Input)
	d.add("match", "优先找直接匹配", "assertBundlePlatform", "slices.Contains(available, host)", "本例给定了有效清单。允许 Linux 时，普通发行版和运行于 WSL 的发行版都能直接命中。", fmt.Sprintf("直接命中 %t", slices.Contains(allowed, "linux")))
	d.add("special", "再看特殊环境", "isWsl", "host == \"linux\"", "允许列表仅写 WSL 时，需要额外证据才接纳宿主。单看 Linux 这个字符串无法得出结论。", out)
}

func (d *example) releasewindowExample(mode string) {
	current := "v1.2.0-rc.1"
	if mode == "stable" {
		current = "v1.2.0"
	} else if mode == "old" {
		current = "v1.1.0-rc.1"
	}
	low, high := "v1.1.0", "v1.2.0"
	d.Input = current + "，允许 [" + low + ", " + high + ")"
	out := "超出范围"
	if learn.InVersionWindow(current, low, high) {
		out = "在范围内"
	}
	d.add("parse", "检查三个版本", "runtimeVersionOf", "semver.IsValid(current)", "版本字符串需要按语义化版本解析。练习库使用带 v 的写法，真实运行时在边界做转换。", d.Input)
	d.add("host", "找到比较对象", "getDshRuntimeVersion", "above := semver.Compare", "拿宿主当前运行的版本对照下界。候选版排在同一数字的正式版之前，可能尚未到达下界。", "运行时 "+current+"，下界 "+low)
	d.add("limit", "核对不包含的上界", "satisfies", "below := semver.Compare", "范围允许比较预发布版。刚好等于正式上界就已越界，稍早的候选版却有机会满足两边。", out)
}

func (d *example) pluginengineExample(mode string) {
	peers := map[string]string{"@deepseek-ai/dsh-tools": "^3", "shop": "1"}
	var engine *string
	if mode == "engine" {
		v := "^2"
		engine = &v
	}
	if mode == "other" {
		delete(peers, "@deepseek-ai/dsh-tools")
	}
	d.Input = fmt.Sprintf("显式引擎 %t，依赖 %d 项", engine != nil, len(peers))
	rules := learn.RuntimeRules(engine, peers)
	out := "无"
	for k := range rules {
		out = k
	}
	d.add("engine", "寻找显式声明", "unmetRequirements", "if engine != nil", "同伴依赖描述运行时需要提供的其他包。如果声明了专门的引擎要求，直接选取这一条规则。", d.Input)
	d.add("peers", "过滤运行时相关包", "peerDependencies", "strings.HasPrefix(name", "显式引擎缺席时才需要查同伴依赖。普通商品包的要求交给安装程序处理，不放进这里。", fmt.Sprintf("得到 %d 条运行时规则", len(rules)))
	d.add("check", "决定下一步比较谁", "evaluatePluginCompatibility", "return out", "小实验只选出规则来源，真实检查还会求出没有满足的规则，再查是否已经授权一个精确例外。", out)
}

func (d *example) exactpairExample(mode string) {
	key, rt := "@shop/fruit@1.2.0", "0.2.3-alpha.3"
	if mode == "floating" {
		key = "@shop/fruit@^1.2.0"
	} else if mode == "short" {
		rt = "0.2"
	}
	d.Input = key + "，宿主 " + rt
	name, v, ok := learn.VersionPair(key, rt)
	out := "拒绝"
	if ok {
		out = name + " 和 " + v
	}
	d.add("identity", "先保留包的全名", "PACKAGE_NAME", "strings.LastIndexByte", "作用域包最前面的符号属于包名，只有最后一个符号把名称与插件版本隔开。", d.Input)
	d.add("exact", "检查三段数字与后缀", "isExactPluginVersion", "strings.Count(main", "版本范围会随时间匹配其他版本，不能代表用户已确认的精确版本。预发布后缀可以保留。", "插件 "+key[strings.LastIndexByte(key, '@')+1:])
	d.add("pair", "对照运行时版本", "validatePluginVersionExemption", "!exact(current)", "放行一条记录要同时限制插件和宿主两个版本，任一处缩写都不能自动扩大许可范围。", out)
}

func (d *example) policyhealthExample(mode string) {
	bits := []bool{true, mode == "valid"}
	read := mode != "broken"
	d.Input = fmt.Sprintf("文档可读 %t，第一项有效，第二项有效 %t", read, bits[1])
	n, w := learn.RecordHealth(read, bits)
	perm := "只读"
	if w {
		perm = "可写"
	}
	d.add("read", "先看文件能否解释", "readProfileCompatibility", "if !readable", "文件完全无法解析时，没有任何依据去保留其中一部分。这时向调用方返回空视图并阻止写回。", fmt.Sprintf("文档可读 %t", read))
	d.add("keep", "逐项判断", "isVersionList", "for _, ok := range records", "文件结构正常时才有机会继续检查每一条记录。独立的有效记录仍可用于当前加载判断。", fmt.Sprintf("能解释 %d 项", n))
	d.add("safe", "评估写回损失", "rewritable", "kept == len(records)", "只用理解的部分重建文件会删掉坏记录。让调用方先修复文件，再申请写入新的授权。", fmt.Sprintf("保留 %d 项，%s", n, perm))
}

func (d *example) grantversionExample(mode string) {
	old := []string{"1.0.0"}
	current := "2.0.0"
	target := current
	if mode == "remove" || mode == "wrong" {
		target = old[0]
	}
	on := mode != "remove"
	d.Input = fmt.Sprintf("实际 %s，目标 %s，新增 %t，确认风险 %t", current, target, on, mode != "risk")
	next, ok := learn.AdjustGrant(old, current, target, on, mode != "risk")
	out := "拒绝"
	if ok {
		out = "两项"
		if len(next) == 0 {
			out = "已清空"
		}
	}
	d.add("risk", "区分新增与撤销", "setProfileVersionExemption", "if on &&", "新增许可会扩大可加载的范围，先核实运行时和风险确认。撤销旧许可会缩小范围，允许执行。", d.Input)
	d.add("copy", "用最新状态做决定", "withFileLock", "slices.Clone(old)", "真实宿主先拿锁再读。练习把拿锁后读到的列表当作输入，复制一份再改，保留变更前的证据。", fmt.Sprintf("此前 %v", old))
	d.add("store", "只影响指定版本", "writeFileAtomic", "slices.DeleteFunc", "撤销时保留其他版本，新增时跳过重复项。如果这个键不再对应任何版本，可以一并移除空键。", out)
}

func (d *example) selectbundleExample(mode string) {
	list := []string{"core", "extra"}
	name := "extra"
	on := mode == "on" || mode == "new"
	if mode == "on" {
		list = list[:1]
	} else if mode == "core" {
		name = "core"
	} else if mode == "new" {
		name = "fruit"
	}
	d.Input = fmt.Sprintf("起点 %v，目标 %s，启用 %t", list, name, on)
	next, ok := learn.ChooseBundle(list, name, on, name != "extra", name == "core")
	out := "拒绝"
	if ok {
		out = strings.Join(next, " → ")
	}
	d.add("previous", "确认当前选择", "setBundleEnabled", "selected := slices.Contains", "安装和选择是不同操作。这里仅改变宿主应当尝试加载的包，其他依赖文件不随之删除。", d.Input)
	d.add("ready", "判断启用资格", "selectBundle", "on && !ready", "准备加载的新包必须能解析并且兼容宿主，已选的损坏包却需要一条能脱离清单的路径。", fmt.Sprintf("包满足启用条件 %t", name != "extra"))
	d.add("protect", "维持管理能力和顺序", "protectsManager", "selected && protected", "如果停用会连管理入口一起撤掉，直接拒绝。其他情况下只移除目标或把新增包放在最后。", out)
}

func (d *example) applychangeExample(mode string) {
	after := "关"
	if mode == "before" {
		after = "开"
	}
	hot := mode != "cold"
	fail := mode == "after" || mode == "before"
	d.Input = fmt.Sprintf("原值开，最终%s，热更新 %t，应用失败 %t", after, hot, fail)
	changed, result := learn.ApplyReceipt("开", after, hot, fail)
	state := "未改"
	if changed {
		state = "已改"
	}
	d.add("start", "开始变更", "change", "func ApplyReceipt", "发出操作请求时还不能预知是否成功，先记下目标与起始状态，方便完成时对照。", "请求停用，原值开")
	d.add("apply", "检查应用方式", "withFileLock", "if !hot", "没有热更新能力时，写对配置也需要等到下一次启动。有热更新服务时还可能在重载阶段失败。", fmt.Sprintf("热更新 %t", hot))
	d.add("settle", "保存操作的实际结果", "application", "if failed", "缺少重启能力与操作失败有不同的处理办法。应用失败要保留失败状态，避免把错误归为普通待重启。", result)
	d.add("diff", "另算磁盘是否有变化", "diskState", "changed := before != after", "最后再对比硬盘。相同错误可以发生在写入之前或之后，看回执两个维度才能决定如何恢复。", state+"，"+result)
}

func (d *example) stopprofileExample(mode string) {
	hot := mode != "started"
	started := mode != "free"
	active := mode == "used"
	d.Input = fmt.Sprintf("热更新 %t，随启动加载 %t，仍在占用 %t", hot, started, active)
	out := "禁止移除"
	if learn.CanUninstall(true, hot, started, active) {
		out = "可以移除"
	}
	d.add("boot", "核对启动清单", "removeBundle", "if !hot && started", "用户已经停用的包可能仍在当前进程占用。缺少热更新时，先检查本次启动曾经加载哪些包。", d.Input)
	d.add("live", "核对当前活动条目", "contributions", "return !active", "拥有热更新服务也不能略过占用检查。必须等之前贡献的实例释放资源，再推进到下一步。", fmt.Sprintf("仍在占用 %t", active))
	d.add("remove", "决定是否允许移除", "runPnpm", "if !removable", "练习只计算准入。实际调用还要确认管理权，检查包管理器是否成功退出，最后再发布变化。", out)
}

func (d *example) operationnameExample(mode string) {
	spec := "@shop/fruit@1.2.0"
	if mode == "local" {
		spec = "../fruit"
	} else if mode == "bad" {
		spec = "two words"
	}
	d.Input = spec
	out := learn.ReportedPackage(spec)
	if out == "" {
		out = "隐藏"
	}
	d.add("parse", "先分离包名与版本", "installOperationTarget", "strings.IndexByte", "作用域包本身含有分隔符，找版本时跳过第一个字符。运行时还会先校验整个输入是否合法。", d.Input)
	d.add("select", "按操作类型选择字段", "operationTarget", "pattern := regexp", "路径与原始地址不应进入诊断。这里只认注册表名称，实例类操作则用另一套实际条目核验。", "候选来自安装请求")
	d.add("log", "输出最少诊断信息", "reportOperation", "if !pattern.MatchString", "诊断仍能通过操作编号和阶段串联。隐去目标并不影响它报告何时开始、是否完成或失败。", out)
}

func (d *example) pluginrequestExample(mode string) {
	v := mode == "on"
	ptr := &v
	if mode == "missing" {
		ptr = nil
	}
	d.Input = fmt.Sprintf("已启用入口 %t，传入字段 %t，值 %t", mode != "closed", ptr != nil, v)
	out := learn.AllowPluginCall(true, mode != "closed", ptr)
	d.add("request", "确认调用入口", "setPluginEnabled", "if !host || !configured", "原版由宿主暴露管理服务，课程要求两个显式开关才能进入服务，避免普通会话触及真实配置。", d.Input)
	d.add("presence", "区分缺省与关闭", "reload", "if enabled == nil", "空指针说明还没有可执行的目标，只有存在布尔值时，才需要判断是否继续写入和重载。", fmt.Sprintf("有明确目标 %t", ptr != nil))
	d.add("call", "传递明确的值", "overridden", "if *enabled", "有了明确的目标，才能在调用后检查实际状态是否相符。这里仅显示请求意图，回执由服务产生。", out)
}

func (d *example) pluginroundExample(mode string) {
	items := []learn.FreshMention{{Source: "user", Package: "fruit"}, {New: true, Source: "plugin-reference", Package: "fruit"}}
	if mode == "twice" {
		item := learn.FreshMention{New: true, Source: "user", Package: "fruit"}
		items = append(items, item, item)
	} else if mode == "fresh" {
		items = append(items, learn.FreshMention{New: true, Source: "user", Package: "stock"})
	}
	d.Input = fmt.Sprintf("共 %d 条，第一条是历史，第二条是资料", len(items))
	names := learn.FreshReferences(items)
	out := strings.Join(names, " → ")
	if out == "" {
		out = "无新引用"
	}
	d.add("input", "选出本步用户输入", "installPluginReference", "!v.New || v.Source", "旧消息已在上下文中，重复使用会把过时资料再查一次。新追加的插件资料也不应触发下一轮查找。", d.Input)
	d.add("unique", "按包名保留首次提及", "expandPluginReferenceMessages", "seen[v.Package] = true", "用户可以为同一个包取不同的显示名，查询和计数应当只使用包的身份，避免浪费模型上下文。", fmt.Sprintf("还需查 %d 个包", len(names)))
	d.add("context", "决定是否附带新资料", "createUserMessage", "out = append(out", "只把本步需要的包交给渲染器，另建带来源的资料消息。没有新引用时，保留历史而不新增内容。", out)
}
