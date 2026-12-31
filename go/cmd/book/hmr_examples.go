package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) hmrExample(mode string) error {
	modes := map[string][]string{
		"stocklive":     {"off", "same", "upgrade", "start"},
		"filemark":      {"equal", "replace", "missing", "edge", "old"},
		"keepsample":    {"during", "pending", "late", "early"},
		"watchroot":     {"new", "alias", "blocked"},
		"onechange":     {"burst", "apart", "close"},
		"reloadqueue":   {"fail", "nested", "cancel", "close"},
		"importwalk":    {"one", "loop", "diamond"},
		"fiberowner":    {"parent", "missing", "cycle", "own"},
		"holdmodule":    {"mixed", "foreign", "safe"},
		"updatecycle":   {"loop", "blocked", "sibling"},
		"manifestwalk":  {"nested", "limit", "side"},
		"mappedmove":    {"moved", "inplace", "drop"},
		"profilestamp":  {"same", "failed", "manual", "change"},
		"preparesource": {"all", "fail", "late"},
		"swapattempt":   {"second", "first", "third", "ok"},
		"recoverbatch":  {"restore", "failed", "first"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown hmr mode")
	}
	switch d.Sample {
	case "stocklive":
		d.stockliveExample(mode)
	case "filemark":
		d.filemarkExample(mode)
	case "keepsample":
		d.keepsampleExample(mode)
	case "watchroot":
		d.watchrootExample(mode)
	case "onechange":
		d.onechangeExample(mode)
	case "reloadqueue":
		d.reloadqueueExample(mode)
	case "importwalk":
		d.importwalkExample(mode)
	case "fiberowner":
		d.fiberownerExample(mode)
	case "holdmodule":
		d.holdmoduleExample(mode)
	case "updatecycle":
		d.updatecycleExample(mode)
	case "manifestwalk":
		d.manifestwalkExample(mode)
	case "mappedmove":
		d.mappedmoveExample(mode)
	case "profilestamp":
		d.profilestampExample(mode)
	case "preparesource":
		d.preparesourceExample(mode)
	case "swapattempt":
		d.swapattemptExample(mode)
	case "recoverbatch":
		d.recoverbatchExample(mode)
	}
	return nil
}

func (d *example) stockliveExample(mode string) {
	old, next := "v1", "v1"
	on := mode != "off"
	if mode == "upgrade" {
		next = "v2"
	}
	if mode == "start" {
		old = ""
	}
	d.Input = fmt.Sprintf("旧版本 %q，候选 %s，启用 %t", old, next, on)
	actions := learn.LiveTransition(old, next, on)
	result := strings.Join(actions, " → ")
	if result == "" {
		result = "保留实例"
	}
	d.add("config", "读磁盘开关", "reload", "if !enabled", "把将要生效的配置与当前运行的版本分别读出来，关闭开关意味着希望没有运行实例。", d.Input)
	d.add("reuse", "判断能否复用", "reconcileProfile", "if current == desired", "版本和期望开关都没变就跳过，避免重复刷新令正在进行的调用失去资源。", fmt.Sprintf("实际需要 %d 个动作", len(actions)))
	d.add("apply", "执行生命周期", "introduced", "actions = append(actions, \"start \"", "先停掉不用的实例才激活替代版本。运行时额外验证启动结果并报告失败。", result)
}

func (d *example) filemarkExample(mode string) {
	prev, now := "41/8/3000", "41/8/3000"
	known := mode != "edge" && mode != "old"
	if mode == "replace" {
		now = "42/8/3000"
	}
	if mode == "missing" {
		now = ""
	}
	when := 3000
	if !known {
		prev = ""
	}
	if mode == "old" {
		when = 2999
		now = "41/8/2999"
	}
	d.Input = fmt.Sprintf("原 %q，现 %q", prev, now)
	result := "沿用"
	if learn.ModuleStale(prev, now, known, when, 5000) {
		result = "重新核对"
	}
	d.add("identity", "比较三元组", "identityOf", "if now == \"\"", "文件标记依次为编号、长度、修改毫秒数。只改变第一项也能表达一次同长度的原子替换。", d.Input)
	d.add("known", "选择判断依据", "compare", "return now != then", "已知路径比较完整身份。缺少历史基线时再参考时间，此处采样点为五千毫秒。", fmt.Sprintf("有记录 %t，修改于 %d", known, when))
	d.add("boundary", "处理精度边界", "TIMESTAMP_RESOLUTION_MS", "return modified >= sampled-2000", "首次遇到的文件只要修改时刻达到三千毫秒就重新核对。两秒窗口不影响有记录的路径。", result)
}

func (d *example) keepsampleExample(mode string) {
	hold, compared := mode == "pending", mode == "during" || mode == "pending"
	when := 11
	if mode == "early" {
		when = 9
	}
	d.Input = fmt.Sprintf("旧 v1，已比较 %t，磁盘 v3", compared)
	v := learn.RememberSample("v1", "v2", "v3", hold, compared, when, 10)
	result := "记住 " + v
	if v == "" {
		result = "暂不确认"
	}
	d.add("clock", "在比较之前取样", "comparedAt", "func RememberSample", "把采样时间固定为十。已经比较的条目当时读到第二版，等到提交时磁盘上已经是第三版。", d.Input)
	d.add("keep", "判断是否推迟", "observe", "if retained", "待重启项继续保留第一版。对于可替换项优先采用先前比较过的样本。", fmt.Sprintf("推迟 %t，第三版写于 %d", hold, when))
	d.add("finish", "写入下次的基线", "retained", "if modified > at", "未比较的新文件只有在采样前就存在才记住。让并发保存的版本留到下一次检查。", result)
}

func (d *example) watchrootExample(mode string) {
	file := "/shop/new/patch"
	if mode == "alias" {
		file = "/alias/new/patch"
	}
	if mode == "blocked" {
		file = "/file/new/patch"
	}
	dirs := map[string]string{"/shop": "/shop", "/alias": "/shop", "/file": ""}
	d.Input = file
	result, ok := learn.WatchTarget(file, dirs)
	if !ok {
		result = "拒绝登记"
	}
	d.add("parent", "从父路径开始", "findWatchRoot", "dir, rest := path.Dir(file)", "new 这层目录还没创建。先保留目标文件名，向上走到一个真实存在的目录。", file)
	d.add("resolve", "分别处理缺失与错误", "canonicalRoot", "if real, ok := dirs[dir]", "普通文件不能作为监听根，别名目录则可以解析到商店的真实位置。", fmt.Sprintf("找到了目录 %t", ok))
	d.add("target", "拼回剩余路径", "configPaths", "return path.Join(real, rest)", "相同目标的不同父目录拼写会收敛到一个登记键。运行时对同键的第二次订阅报错。", result)
}

func (d *example) onechangeExample(mode string) {
	events := []string{"change", "change", "change", "done", "done"}
	if mode == "apart" {
		events = []string{"change", "done", "change", "done", "change", "done"}
	}
	if mode == "close" {
		events = []string{"change", "change", "close", "done"}
	}
	d.Input = strings.Join(events, " ")
	count := learn.DirtyPasses(events)
	d.add("arrive", "第一份通知", "onChange", "case \"change\"", "第一份 change 启动一次刷新。后续通知到达时先检查前一轮是否仍然运行。", d.Input)
	d.add("mark", "只留一次补跑", "dirty", "dirty = true", "用前两次事件重放一次，注意第一轮没返回时即使又有通知也不会启动第二个并发回调。", fmt.Sprintf("前两个事件已启动 %d 轮", learn.DirtyPasses(events[:2])))
	d.add("close", "完成或停止", "dispose", "case \"close\"", "done 到达时按标记补跑。外部关闭停止后续调度，并等待现有回调释放占用的资源。", fmt.Sprintf("执行 %d 轮", count))
}

func (d *example) reloadqueueExample(mode string) {
	events := []string{"save", "fail", "retry"}
	if mode == "nested" {
		events = []string{"save", "nested", "next"}
	}
	if mode == "cancel" {
		events = []string{"save", "canceled", "next"}
	}
	if mode == "close" {
		events = []string{"save", "close", "next"}
	}
	d.Input = strings.Join(events, " ")
	ran := learn.ReloadTurns(events)
	d.add("arrive", "分离嵌套操作", "executing", "case \"nested\", \"canceled\"", "回调内再次提交同队列的工作会形成自我等待。先检查事务标记，拒绝这次重入。", d.Input)
	d.add("handoff", "看实际占用次数", "operations", "ran = append(ran, op)", "失败的操作已经用掉一轮，必须交还执行权。排队取消的操作则不会进入回调。", fmt.Sprintf("进入回调 %d 次", len(ran)))
	d.add("closed", "记录最终执行顺序", "closing", "case \"close\"", "关闭之后的新操作不会开始。进阶版还会检查已经入队、尚未拿到执行权的请求。", strings.Join(ran, " → "))
}

func (d *example) importwalkExample(mode string) {
	users := map[string][]string{"price": {"stock"}}
	if mode == "loop" {
		users["stock"] = []string{"cart"}
		users["cart"] = []string{"stock"}
	}
	if mode == "diamond" {
		users["price"] = []string{"stock", "cart"}
		users["stock"] = []string{"bill"}
		users["cart"] = []string{"bill"}
	}
	d.Input = "price → " + strings.Join(users["price"], " ")
	out := learn.ImpactedModules("price", users)
	d.add("edge", "先倒过来读边", "moduleGraph", "for _, user := range users", "左侧是被修改的文件，右侧是直接使用它的模块。沿使用者方向继续追踪到业务入口。", d.Input)
	d.add("dedupe", "每个名字入队一次", "affected", "if touched[user]", "入队时立即标记可以挡住两条路径汇合和回边，不必等到节点出队才判断。", fmt.Sprintf("共 %d 个不同模块", len(out)))
	d.add("fanout", "得到候选模块", "pluginsOf", "return queue", "这里展示发现顺序。运行时还要从候选模块找到导出的插件，再找到每个运行实例。", strings.Join(out, " → "))
}

func (d *example) fiberownerExample(mode string) {
	parents := map[string]string{"item": "stock", "stock": "group"}
	if mode == "cycle" {
		parents["group"] = "stock"
	}
	managed := map[string]bool{"stock": true, "item": mode == "own"}
	affected := map[string]bool{"item": true, "stock": mode == "parent"}
	d.Input = fmt.Sprintf("item 受管 %t，stock 受影响 %t", managed["item"], affected["stock"])
	owner := learn.ManagedAncestor("item", parents, managed, affected)
	result := "归属 " + owner
	if owner == "" {
		result = "没有归属"
	}
	d.add("managed", "确认托管范围", "managed", "func ManagedAncestor", "从已登记的实例开始核对。item 有自己的配置行时可以直接找到这一轮的负责人。", d.Input)
	d.add("changed", "沿父链判断", "affectedFibers", "if managed[id] && affected[id]", "祖先除了受管还要在本次变更中一起重建。课堂加入循环检测，避免损坏的父链导致无限遍历。", fmt.Sprintf("父链有回边 %t", parents["group"] != ""))
	d.add("owner", "知道谁能重建", "owner", "return id", "判断依据是同时满足托管与受影响的最近实例。找不到它就不能自动停用这个子项。", result)
}

func (d *example) holdmoduleExample(mode string) {
	host := mode == "mixed"
	owners := []string{"stock", ""}
	if mode == "safe" {
		owners[1] = "cart"
	}
	d.Input = fmt.Sprintf("引用者含宿主 %t", host)
	reason := learn.ReplacementReason(host, owners)
	if reason == "" {
		reason = "可以更新"
	}
	d.add("host", "先看宿主", "reason", "if usesHost", "宿主本身也依赖这个文件时，重载它会影响协调更新的代码，优先要求重启。", d.Input)
	d.add("guard", "逐个确认归属", "evicted", "if id == \"\"", "核对所有受影响的实例。哪怕只有一个缺少恢复入口，也不能把该文件标成可替换。", fmt.Sprintf("两行归属 %q", owners))
	d.add("decision", "记录这条文件的判断", "stopPlanned", "return \"\"", "把等待原因记在文件名旁。其他文件可以独立判断，调用方再决定整批怎么处理。", reason)
}

func (d *example) updatecycleExample(mode string) {
	deps := map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a"}}
	if mode == "blocked" {
		deps["c"] = []string{"b"}
	}
	if mode == "sibling" {
		deps["a"] = []string{"b", "x"}
		deps["x"] = []string{"y"}
		deps["y"] = []string{"x"}
	}
	d.Input = fmt.Sprintf("入口 a 直接引用 %v", deps["a"])
	accepted := learn.LinkedCycle("a", deps)
	d.add("seed", "从本地入口开始", "isExcluded", "reachable := dependenciesOf", "只在入口可读到的本地依赖中查找。先去掉宿主、内置模块和外部包，再读这个小图。", d.Input)
	d.add("back", "反向查找", "isAccepted", "reverse[to] = append", "反过来记录每条边，检查从入口出发可以走到的模块，哪些同时又能回到入口。", fmt.Sprintf("c 的下游为 %v", deps["c"]))
	d.add("accept", "排除无关闭环", "declined", "return dependenciesOf(changed, reverse)", "顺序为反向遍历的发现顺序。一个环即使可以一直走，只要走不回改动入口也没有资格加入。", strings.Join(accepted, " → "))
}

func (d *example) manifestwalkExample(mode string) {
	file, root := "/shop/src/lib/a.mjs", "/shop"
	if mode == "limit" {
		root = "/shop/src"
	}
	if mode == "side" {
		file = "/shop2/a.mjs"
	}
	exists := map[string]bool{"/package.json": true, "/shop/package.json": true, "/shop/src/package.json": true, "/shop2/package.json": true}
	d.Input = file + "，允许根 " + root
	items := learn.NearbyManifests(file, root, exists)
	result := strings.Join(items, " → ")
	if result == "" {
		result = "没有清单"
	}
	d.add("roots", "划出可查范围", "profileRoots", "if !path.IsAbs(file)", "示例只用一个规范目录。真实运行时还要收集链接包的真实位置，按目录边界判断包含关系。", d.Input)
	d.add("up", "逐层向上走", "packageManifests", "candidate := path.Join", "每层只检查包清单文件，缺一层继续向上，同名前缀的邻居没有资格加入。", fmt.Sprintf("发现 %d 份", len(items)))
	d.add("expire", "得到失效顺序", "invalidate", "if dir == root", "允许检查根本身，在它之上就必须停下。把收集的清单交给失效过程后再处理模块。", result)
}

func (d *example) mappedmoveExample(mode string) {
	old := map[string]string{"stock": "one"}
	name, dir := "stock", "two"
	if mode == "inplace" {
		dir = "one"
	}
	if mode == "drop" {
		name = "cart"
	}
	next := map[string]string{name: dir}
	d.Input = "stock → one，候选 " + name + " → " + dir
	result := "继续核对"
	if learn.MovedBundle(old, next) {
		result = "package-moved"
	}
	d.add("propose", "先算候选表", "computeLatestResolution", "for name, dir := range next", "相同名字可能在下一轮指向另一个真实目录。准备下一份映射时原来的映射仍然有效。", d.Input)
	d.add("compare", "只比较保留的名字", "publish", "old, ok := before[name]", "单独移除旧包不能被误判为同名换目录。原地更新也还要继续核对文件身份。", fmt.Sprintf("仍有同名项 %t", old[name] != ""))
	d.add("publish", "说明发布结果", "ResolutionRestartRequired", "return true", "当已有包被映射到别处，要求重启并保留原映射。本章推演只覆盖一种拒绝发布的原因。", result)
}

func (d *example) profilestampExample(mode string) {
	events := []learn.ProfileEdit{{Bundles: "stock"}, {Bundles: "stock", Patch: "off", Failed: mode == "failed"}, {Bundles: "stock", Patch: "off", Manual: mode == "manual"}}
	if mode == "change" {
		events[2].Bundles = "cart"
	}
	d.Input = fmt.Sprintf("第 1 次变更失败 %t，末次选择 %s", events[1].Failed, events[2].Bundles)
	ran := learn.RefreshDecisions(events)
	d.add("select", "比较选择和覆盖", "lastBundles", "stamp := [2]string", "用第零次刷新建立基线，第一份变更加入停用补丁。只修改普通包元数据不改变这两个字段。", d.Input)
	d.add("same", "决定末次是否跳过", "lastInputs", "if valid && !edit.Manual", "成功处理的输入可以去重。手动刷新要允许再跑，检查那些内容没变、实现却已修复的模块。", fmt.Sprintf("强制重试 %t", events[2].Manual))
	d.add("record", "失败不推进标记", "requiredIds", "if !edit.Failed", "只有成功的输入成为比较基线。若第一次应用补丁失败，再看到相同通知仍然需要处理。", fmt.Sprintf("执行 %v", ran))
}

func (d *example) preparesourceExample(mode string) {
	active := []string{"stock", "cart", "stock"}
	changed := map[string]bool{"stock": true, "cart": true}
	bad := ""
	if mode == "fail" {
		bad = "cart"
	}
	if mode == "late" {
		changed = map[string]bool{"gone": true}
	}
	d.Input = fmt.Sprintf("运行 %v，变更 %v", active, changed)
	prepared, ok := learn.StageFactories(active, changed, bad)
	result := "准备 " + strings.Join(prepared, " ")
	if !ok {
		result = "不停止旧版"
	} else if len(prepared) == 0 {
		result = "没有候选"
	}
	d.add("match", "匹配正在运行的项", "loadDependencies", "if seen[name] || !changed[name]", "忽略已经停用的模块，为仍在使用的模块按运行顺序准备候选，多个实例可以共用一次加载。", d.Input)
	d.add("retain", "暂不改动实例", "generations", "if name == broken", "准备过程中仍保留旧启动函数及配置。即使第一份已经准备好，后续失败也会令整个批次停止准备。", fmt.Sprintf("导入故障 %q，旧实例 %d 个", bad, len(active)))
	d.add("ready", "交出完整候选表", "importRemaining", "prepared = append", "待整批都能导入才允许后续切换。空批次表示没有匹配项，它和导入失败要分开报告。", result)
}

func (d *example) swapattemptExample(mode string) {
	order := []string{"stock", "cart", "bill"}
	bad := map[string]string{"first": "stock", "second": "cart", "third": "bill"}[mode]
	d.Input = fmt.Sprintf("顺序 %v，启动故障 %q", order, bad)
	ran, removed := learn.AttemptSwaps(order, bad)
	result := "完成切换"
	if len(removed) > 0 {
		result = "恢复 " + strings.Join(removed, " ")
	}
	d.add("inputs", "候选已经全部可加载", "attempts", "for _, id := range order", "把导入阶段排除后再注入启动故障。所有候选可加载，也可能在运行插件时才发现缺失的资源。", d.Input)
	d.add("removed", "停止前登记", "removed", "removed = append(removed, id)", "某个新版启动失败时，它对应的旧版也已经停过。先登记再启动，才能保留这一项。", fmt.Sprintf("新版已启动 %v", ran))
	d.add("prefix", "只恢复已停前缀", "reload", "return started, removed", "从首项到失败项都要恢复，后面未尝试的旧实例仍在运行。成功时不需要执行任何恢复动作。", result)
}

func (d *example) recoverbatchExample(mode string) {
	removed := []string{"stock", "cart"}
	running := map[string]bool{"stock": true}
	failed := ""
	if mode == "failed" {
		failed = "stock"
	}
	if mode == "first" {
		removed = removed[:1]
		delete(running, "stock")
	}
	d.Input = fmt.Sprintf("停过 %v，新版存活 %v", removed, running)
	actions := learn.RestoreBatch(removed, running, failed)
	d.add("stop", "先撤回已经上线的新版", "activated", "if replaced[id]", "只停掉仍然运行的候选，未启动成功的候选也要找回各自的旧实例。不能重新加载磁盘上的坏版本。", d.Input)
	d.add("retry", "逐个重放旧启动函数", "reload", "if id == failed", "恢复一个实例时遇到错误就保留未运行状态，继续恢复后续条目，并把原始错误返回给调用方。", fmt.Sprintf("恢复失败 %q", failed))
	d.add("report", "确认实际状态", "updateEntries", "return actions", "切换失败后要能说清哪些服务已恢复，哪些仍不可用。这里展示补救动作，成功发布要走另一条路径。", strings.Join(actions, " → "))
}
