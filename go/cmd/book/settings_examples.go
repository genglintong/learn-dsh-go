package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) settingsExample(mode string) error {
	modes := map[string][]string{
		"livefields":   {"one", "all", "none"},
		"formlayers":   {"zero", "empty", "fallback"},
		"formdefaults": {"nested", "field", "plain"},
		"secretslots":  {"union", "missing", "different"},
		"formmerge":    {"patch", "replace", "empty"},
		"slotindex":    {"append", "alias", "nested", "first"},
		"resetfield":   {"object", "array", "absent"},
		"coldfields":   {"change", "remove", "other"},
		"formcheck":    {"bad", "valid", "missing"},
		"autopage":     {"late", "release", "duplicate"},
		"formversion":  {"hidden", "page", "returning", "same"},
		"staleform":    {"stale", "refresh", "another"},
		"legacyform":   {"linux", "windows", "ui", "again"},
		"formremote":   {"conflict", "invalid", "disposed", "save"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown settings mode")
	}
	switch d.Sample {
	case "livefields":
		d.livefieldsExample(mode)
	case "formlayers":
		d.formlayersExample(mode)
	case "formdefaults":
		d.formdefaultsExample(mode)
	case "secretslots":
		d.secretslotsExample(mode)
	case "formmerge":
		d.formmergeExample(mode)
	case "slotindex":
		d.slotindexExample(mode)
	case "resetfield":
		d.resetfieldExample(mode)
	case "coldfields":
		d.coldfieldsExample(mode)
	case "formcheck":
		d.formcheckExample(mode)
	case "autopage":
		d.autopageExample(mode)
	case "formversion":
		d.formversionExample(mode)
	case "staleform":
		d.staleformExample(mode)
	case "legacyform":
		d.legacyformExample(mode)
	case "formremote":
		d.formremoteExample(mode)
	}
	return nil
}

func (d *example) livefieldsExample(mode string) {
	page := learn.FormField{Name: "page", Live: mode == "all", Children: []learn.FormField{{Name: "accent", Live: mode == "one"}, {Name: "host"}}}
	d.Input = "page → accent / host"
	result := learn.EditableFields([]learn.FormField{page})
	out := strings.Join(result, ", ")
	if out == "" {
		out = "不生成页面"
	}
	d.add("entry", "找配置的归属", "SettingsForms", "for _, field := range fields", "表单从已启用插件的字段树起步。顶层 page 是一个容器，自己的开关会影响所有子项。", d.Input)
	d.add("subtree", "决定何时停止递归", "volatileForm", "if field.Live", "一旦父节点自己允许在线修改，就把整个分支交给它。否则还得逐个问子项。", fmt.Sprintf("整页 %t，颜色 %t", page.Live, page.Children[0].Live))
	d.add("view", "隐藏没有内容的页", "FiberState", "return names", "普通字段可以留在插件里继续工作。没有任何可编辑后代时，整页都不加入描述。", out)
}

func (d *example) formlayersExample(mode string) {
	i, u := 4, 0
	var inherited, user *int
	if mode != "fallback" {
		inherited = &i
	}
	if mode == "zero" {
		user = &u
	}
	d.Input = "默认 7，选项 " + mode
	base, value, written := learn.FormLayers(7, inherited, user)
	d.add("base", "单独计算继承层", "inheritedConfig", "if inherited != nil", "将当前用户补丁暂时拿走，先算剩余层能提供什么。缺少继承值才看字段默认值。", fmt.Sprintf("继承 %d", base))
	d.add("key", "检查字段是否存在", "projectForm", "if user != nil", "指针为空表示没写过。指向数值零仍然是一次明确写入，不能按零值跳过。", fmt.Sprintf("用户提供 %t", user != nil))
	d.add("effective", "三层分开返回", "effectiveConfig", "value = *user", "生效值给控件显示，继承值给重置动作，用户层告诉页面需不需要显示撤销入口。", fmt.Sprintf("继承 %d，生效 %d，写过 %t", base, value, written))
}

func (d *example) formdefaultsExample(mode string) {
	label := "包装"
	item := learn.FormDefault{Default: &label, Hidden: mode != "plain", Required: true, Live: true}
	if mode == "nested" {
		item = learn.FormDefault{Live: true, Children: []learn.FormDefault{item}}
	}
	d.Input = "带默认项的表单"
	out := learn.PublicDefaults(item)
	if mode == "nested" {
		out = out.Children[0]
	}
	d.add("copy", "先分开内部规则", "plainSchema", "out := input", "界面可以删除不应显示的提示。内部规则仍然需要原始默认值和必填约束来校验配置。", fmt.Sprintf("原始在线标记 %t", item.Live))
	d.add("walk", "检查更深的容器", "redactSecrets", "PublicDefaults(v)", "只检查叶子的即时值会漏掉父容器携带的初始数据，复制时必须沿所有子项继续检查。", fmt.Sprintf("子项数量 %d", len(item.Children)))
	d.add("wire", "检查最终输出", "toJSON", "out.Default = nil", "构造表单时去掉只写字段的默认内容和必填标志。普通字段的默认值仍然可用。", fmt.Sprintf("有默认值 %t，必填 %t", out.Default != nil, out.Required))
}

func (d *example) secretslotsExample(mode string) {
	visits := []learn.SecretSlot{{Path: "tray/0/wrap", Set: mode != "missing"}}
	if mode == "union" {
		visits = append(visits, learn.SecretSlot{Path: "tray/0/wrap"})
	}
	if mode == "different" {
		visits = append(visits, learn.SecretSlot{Path: "tray/1/wrap"})
	}
	d.Input = visits[0].Path
	out := learn.SecretSlots(visits)
	count := 0
	for _, v := range out {
		if v.Set {
			count++
		}
	}
	d.add("seen", "只保留存在性", "secrets", "for _, v := range visits", "浏览器只需要知道输入框是否已有内容。第一次经过时记录布尔值，实际内容不进入这个结构。", fmt.Sprintf("首次已填 %t", visits[0].Set))
	d.add("path", "区分同名字段", "walk", "indices[v.Path]", "两张托盘中的同名属性属于不同位置。数组下标和字典键都要计入完整路径。", fmt.Sprintf("访问 %d 次", len(visits)))
	d.add("union", "合并多个分支", "positions", "out[i].Set || v.Set", "同一路径在另一分支里再次出现时，前一次已经见到的填写事实仍然成立。", fmt.Sprintf("%d 个位置，已填 %d", len(out), count))
}

func (d *example) formmergeExample(mode string) {
	base := map[string]string{"accent": "蓝", "score": "4"}
	current := map[string]string{"accent": "绿", "score": "6"}
	patch := map[string]string{"score": "7"}
	if mode == "empty" {
		patch = nil
	}
	d.Input = "继承蓝色，当前绿色"
	out := learn.MergeSetting(base, current, patch, mode != "patch")
	d.add("shape", "先看提交的键", "mergeLayers", "maps.Copy(out, patch)", "两种保存动作都需要按键合并提交的对象。这里把嵌套对象缩成两个独立的属性。", fmt.Sprintf("提交 %d 个键", len(patch)))
	d.add("current", "找当前覆盖", "update", "start := current", "局部更新保留用户已经改过的颜色，只有本次出现的键才会被换掉。", current["accent"]+"，"+current["score"]+" 分")
	d.add("replace", "选底层再覆盖", "replace", "start = base", "替换会从继承值重新出发，这次没有提交颜色时，绿色的旧覆盖自然消失。", out["accent"]+"，"+out["score"]+" 分")
}

func (d *example) slotindexExample(mode string) {
	key := "1"
	if mode == "first" {
		key = "0"
	}
	if mode == "alias" {
		key = "01"
	}
	d.Input = "长度 1，下标 " + key
	direct := mode != "nested"
	i, ok := learn.SlotIndex(key, 1, direct)
	out := "拒绝下标"
	if ok {
		out = fmt.Sprintf("接受位置 %d", i)
	}
	d.add("input", "观察路径的字符串", "applyPathOp", "strconv.Atoi(key)", "路径每一段都是字符串。读者需要先知道当前位置的容器类型，才可以决定是否解析为整数。", d.Input)
	d.add("canonical", "排除其他写法", "Number", "strconv.Itoa(i) != key", "转成整数再转回去能发现前导零和加号。负数即使能原样转回也不应作为下标。", fmt.Sprintf("直接写元素 %t", direct))
	d.add("append", "末尾只接完整元素", "splice", "i == size && directSet", "等于长度的位置还没有元素可遍历。直接赋一个完整元素才有追加的含义。", out)
}

func (d *example) resetfieldExample(mode string) {
	rows := []string{"绿", "黄"}
	blue := "蓝"
	base := &blue
	index := 0
	if mode == "absent" {
		base = nil
		index = 1
	}
	d.Input = strings.Join(rows, " ")
	out := learn.ResetField(rows, index, mode == "array", base)
	d.add("base", "沿路径找继承值", "member", "inherited == nil", "对象路径可能在继承层里有值，也可能完全缺席。两种情况执行取消后结果不同。", fmt.Sprintf("有继承值 %t", base != nil))
	d.add("parent", "先看直接父节点", "mutate", "if array", "直接删除数组项要收紧整个序列。即使继承层同一位置有数据，也不要把它填回来。", fmt.Sprintf("数组 %t，位置 %d", mode == "array", index))
	d.add("restore", "恢复或删除属性", "Reflect", "out[index] = *inherited", "有继承值的对象键恢复旧值，没有继承来源时删除这个键。原始切片要保持原状。", strings.Join(out, " "))
}

func (d *example) coldfieldsExample(mode string) {
	raw := map[string]string{"host": "本地", "accent": "绿"}
	edit := map[string]string{"accent": "蓝"}
	if mode == "remove" {
		edit = nil
	}
	if mode == "other" {
		edit = map[string]string{"host": "外部", "accent": "黄"}
	}
	d.Input = "地址本地，颜色绿"
	out := learn.KeepOrdinary(raw, edit, map[string]bool{"accent": true})
	color := out["accent"]
	if color == "" {
		color = "缺席"
	}
	place := "地址保留"
	if out["host"] != raw["host"] {
		place = "地址改变"
	}
	d.add("scope", "明确授权字段", "isVolatilePath", "if !live[k]", "颜色和地址虽然是兄弟字段，只有颜色得到在线编辑权限。未授权的原配置必须保留。", d.Input)
	d.add("guard", "校验编辑范围", "validatePaths", "if live[k]", "小练习只让授权字段进入合成。真实控制器收到不允许的字段时会拒绝整次请求。", fmt.Sprintf("提交 %d 项", len(edit)))
	d.add("strip", "移走旧颜色再合成", "strip", "return out", "先移走旧的可编辑值，重置时它才不会死灰复燃。普通字段继续使用原始配置。", place+"，颜色 "+color)
}

func (d *example) formcheckExample(mode string) {
	old := learn.ShopSetting{Name: "纸盒", Score: 4}
	valid := learn.ShopSetting{Name: "纸盒", Score: 20}
	bad := learn.ShopSetting{Name: "纸盒", Score: 21}
	changes := []learn.ShopSetting{valid, bad}
	if mode == "valid" {
		changes = []learn.ShopSetting{bad, valid}
	}
	if mode == "missing" {
		changes[1] = learn.ShopSetting{Score: 7}
	}
	d.Input = "当前 4 分"
	out, ok := learn.CheckSetting(old, changes)
	action := "保留"
	if ok {
		action = "提交"
	}
	d.add("data", "保留提交前的快照", "cloneJsonShaped", "next := before", "先保留原配置，再在独立候选上操作。真实入口还会拒绝无法安全表示成普通数据的值。", d.Input)
	d.add("candidate", "按提交顺序构造", "change", "next = candidate", "这批动作依次覆盖同一字段，中途状态只用于下一步，不能提前发布给运行中的插件。", fmt.Sprintf("候选分数 %d → %d", changes[0].Score, changes[1].Score))
	d.add("check", "在生效前验证", "resolveConfig", "next.Score < 1", "最终候选需要同时满足必填与范围约束。失败后外界仍然读到上一份完整配置。", fmt.Sprintf("%s %d 分", action, out.Score))
}

func (d *example) autopageExample(mode string) {
	old := learn.AutoPolicy{Auto: true}
	first := learn.PagePolicy(old, 1, false, false)
	current := learn.PagePolicy(first, 1, true, false)
	if mode == "late" {
		current = learn.PagePolicy(current, 2, false, false)
		current = learn.PagePolicy(current, 1, true, true)
	}
	if mode == "duplicate" {
		current = learn.PagePolicy(first, 2, false, true)
	}
	d.Input = "先登记实例 1 的自定义页"
	d.add("owner", "插件声明专用页面", "configure", "return AutoPolicy{Owner: owner", "模型选择器可以请求关闭自动页面。这样设置依然可读写，界面只需显示一套控件。", d.Input)
	d.add("release", "核对登记身份", "presentations", "if owner == current.Owner", "撤销函数记住当时的登记对象。撤销过一次以后，它再执行也不该移除新的页面。", fmt.Sprintf("登记后自动 %t", first.Auto))
	d.add("result", "只换显示策略", "autoGenerate", "return current", "显示策略有独立的通知。仅仅切换到自定义页并不会使已经读过的配置版本过期。", fmt.Sprintf("归属 %d，自动 %t", current.Owner, current.Auto))
}

func (d *example) formversionExample(mode string) {
	active := learn.SettingVersion{Active: true, Auto: true, Owner: 1, Raw: 7}
	first, _ := learn.FormVersion(learn.SettingVersion{}, active)
	if mode == "returning" {
		first, _ = learn.FormVersion(first, learn.SettingVersion{})
	}
	if mode == "hidden" {
		active.Raw++
	}
	if mode == "page" {
		active.Auto = false
	}
	d.Input = "原始标记 7"
	out, notify := learn.FormVersion(first, active)
	d.add("raw", "比较底层状态", "raw", "old.Raw != update.Raw", "原始标记代表全部字段的内容。只写项变化时，界面看见的普通字段可以一模一样。", fmt.Sprintf("当前标记 %d", active.Raw))
	d.add("signal", "确定是否通知", "document-updated", "old.Auto != update.Auto", "页面策略变化时需要通知使用方。读者重新绘制页面后，手上的配置版本仍可继续使用。", fmt.Sprintf("策略发生变化 %t", first.Auto != active.Auto))
	d.add("reappear", "保留失活的版本", "active", "old.Seen && changed", "首次出现从零开始。卸载一次和重现一次分别推进版本，原来的表单不会重新有效。", fmt.Sprintf("版本 %d，通知 %t", out.Number, notify))
}

func (d *example) staleformExample(mode string) {
	old := learn.PaperForm{Version: 0, Score: 4}
	disk := learn.PaperForm{Version: 1, Score: 7}
	if mode == "another" {
		disk = old
	}
	expected := old.Version
	if mode == "refresh" {
		expected = disk.Version
	}
	d.Input = "试图改成 9 分"
	out, ok := learn.SaveForm(old, disk, &expected, 9)
	action := "拒绝，保留"
	if ok {
		action = "接受，当前"
	}
	d.add("lock", "先等写入权", "exclusive", "current := cached", "用户从页面读到的是旧快照。在它与保存之间允许另一个编辑器先提交，锁不能保护过去。", fmt.Sprintf("表单期望版本 %d", expected))
	d.add("sync", "拿锁后重新取值", "synchronize", "disk != cached", "独占写入区内再次读取配置。只比较进程里缓存的版本会漏掉外部编辑器的保存。", fmt.Sprintf("盘上版本 %d，分数 %d", disk.Version, disk.Score))
	d.add("compare", "比较后才决定写入", "SettingsConflictError", "current.Version != *expected", "冲突时保留新磁盘值。读者看过最新值后可以选择是否把自己的改动再应用一次。", fmt.Sprintf("%s %d 分", action, out.Score))
}

func (d *example) legacyformExample(mode string) {
	key := "shell"
	if mode == "ui" {
		key = "ui-onboarding"
	}
	d.Input = key
	out := learn.LegacySection(key, mode == "windows", mode == "again")
	if out == "" {
		out = "跳过"
	}
	d.add("rename", "核对旧节名称", "LEGACY_SECTION_ENTRIES", "switch key", "迁移前先列出需要改名的节。旧终端入口在不同系统上会交给不同的执行插件。", key)
	d.add("claim", "只允许一次导入", "importLegacyDocument", "if claimed", "来源已经被认领时应跳过。否则每次启动都会拿旧设置覆盖用户刚刚做的新选择。", fmt.Sprintf("已认领 %t", mode == "again"))
	d.add("dispatch", "按目标节再校验", "update", "if windows", "确定目标名称以后仍需通过正常更新路径。改名本身不能跳过插件的字段规则。", out)
}

func (d *example) formremoteExample(mode string) {
	d.Input = "保存 agent-default-model"
	conflict := mode == "conflict"
	bad := mode == "invalid"
	visible := mode != "disposed"
	out := learn.FormReply("agent-default-model", conflict, bad, visible)
	d.add("remote", "定位服务入口", "SettingsController", "namespace == \"\"", "客户端只需要指出具体设置页，宿主负责在已注册的插件中查找它。空名称先被拒绝。", d.Input)
	d.add("save", "区分两种失败", "write", "if rejected", "检查命名空间后再调用写入。超出范围的分数需要用户修改，版本落后需要刷新。", fmt.Sprintf("输入被拒 %t", bad))
	d.add("error", "保留冲突信息", "rejected", "if conflict", "不能把所有错误都归为字段不合法。版本冲突还要告诉调用者它的期望值与最新版本。", fmt.Sprintf("版本冲突 %t", conflict))
	d.add("read", "重新读取脱敏页面", "namespaceView", "if !visible", "即使刚才已成功保存，也可能在响应前卸载了页面。控制器不能返回提交前的旧表单。", out)
}
