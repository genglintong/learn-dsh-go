package main

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing/fstest"

	"dsh-lesson/learn"
)

type launchStep struct{ title, symbol, anchor, note string }
type launchScenario struct {
	modes []string
	steps [3]launchStep
}

var launchScenarios = map[string]launchScenario{
	"argprefix": {[]string{"tail", "value", "empty"}, [3]launchStep{
		{"先认出启动器的前缀", "expanded", "for len(words) > 0", "把首词改成 shop 再改成 --patch，观察短写只在第一个位置展开，选择器不会在后缀中重新生效。"},
		{"一次只取一个文件", "collect", "file, words = words[1]", "把两个 --patch 连写，再令后一项的值等于 --help，单值收集器仍只消费紧挨着的一个参数。"},
		{"把后缀整段交还应用", "passThroughOptions", "return patches, words, true", "顺着未知选项和位置参数的设置看停止条件，再检查启动器为何不能把任务里的 --dump-config 拿走。"},
	}},
	"dumpchoice": {[]string{"same", "mix", "overlay", "app"}, [3]launchStep{
		{"收集独立的选择", "resolveBoot", "for _, mode := range modes", "把三个布尔开关分别置真再数长度，重复指定同一种导出与同时要求两种输出得到不同结果。"},
		{"检查每种模式的前提", "defaultOnly", "if chosen == \"default\"", "先检查有没有应用参数，再看只导出包层时怎样拒绝额外补丁，避免让调用者误以为它已生效。"},
		{"让分发只发生一次", "runDumpConfigSchema", "return chosen, true", "沿着两个导出分支分别看到 YAML 和 JSON 的处理函数，核对控制流没有进入启动应用的分支。"},
	}},
	"profileleaf": {[]string{"shop", "escape", "reserved"}, [3]launchStep{
		{"先隔离桌面专用配置", "rejectElectronProfile", "switch strings.ToLower(name)", "将 desktop 混写大小写，确认在进入应用前就会被拦截，这个判断独立于路径是否合法。"},
		{"在拼接以前限制输入", "resolveProfileDir", "if strings.ContainsAny", "把包含分隔符的名字与单独的点号送入函数，注意原版先验证原始名字，再将它拼到 profiles 下。"},
		{"决定谁有权创建目录", "initProfile", "return !strings.ContainsFunc", "先判断清单是否存在，缺失时只有内置模板能自动创建。合法的自定义名字也可能没有对应的配置。"},
	}},
	"bundleorder": {[]string{"legacy", "order", "copy", "retire"}, [3]launchStep{
		{"用出厂清单确定目标", "PROFILE_TEMPLATES", "legacy :=", "比较 headless 和 sdk-minimal 的包列表，前者在基础层上叠加应用，后者由一个独立包提供配置。"},
		{"只替换已知旧序列", "normalizeShippedProfile", "slices.Equal", "沿 installationOwned 追到有序列表比较，核对一次用户换序为什么足以让迁移提前返回原清单。"},
		{"按原次序移除退役项", "dropRetiredBundles", "for _, name := range selected", "删去退役包后比较长度，观察第二次读取相同清单不会再次写盘，也不会重排用户保留的项目。"},
	}},
	"swapback": {[]string{"back", "winner", "both", "done"}, [3]launchStep{
		{"先在旁边准备新目录", "staging", "if publish == nil", "看 staging 和目标目录的共同父目录，推演创建新模板在中途失败时为什么线上目录仍然完整。"},
		{"失败后重看目标", "existsSync", "if !moved", "观察第二次改名失败后的存在性检查，区分目标空缺和另一个进程刚刚发布成功两种情形。"},
		{"留下可追查的错误", "AggregateError", "return errors.Join", "恢复失败时原版把两次异常装在一起。再看课程为何保留备份，并且只把安全原因交给命令行。"},
	}},
	"layerread": {[]string{"optional", "required", "empty", "invalid"}, [3]launchStep{
		{"缺席只对应一种错误", "loadOptionalPatches", "if optional && errors.Is", "跟踪可选全局层的 ENOENT 分支，再用权限问题代替缺文件，观察其他读取错误为什么仍然失败。"},
		{"显式请求必须兑现", "loadOverlayPatches", "if e != nil", "从同一次读取动作比较命令行文件和可选层，调用方明确要求的覆盖缺席时不能继续用默认价格。"},
		{"交给下一层判定语法", "parsePatchList", "return b, true, nil", "文本可读只是第一关。原版接着检查顶层数组及每一项的映射类型，空文件与空数组因此不同。"},
	}},
	"layerstack": {[]string{"chain", "zero", "base", "repeat"}, [3]launchStep{
		{"先装入包层", "collectConfigDumpLayers", "values :=", "从每个包的名称和补丁列表开始，查看 defaultOnly 的判断发生在访问任何用户文件之前。"},
		{"配置层之后才到全局层", "homePatchPath", "for _, layer := range", "把同一个字段写进两个文件，按追加次序预测最后看到的值。较靠近配置目录的文件不一定胜出。"},
		{"按命令顺序重放覆盖", "patchFiles", "return append(values, cli...)", "把导出层次与实际启动时传入的 patchFiles 对读，一次列出两个文件，核对重复项的相对顺序。"},
	}},
	"pluginurl": {[]string{"relative", "assert", "package"}, [3]launchStep{
		{"区分插入与身份断言", "anchorInsertedPluginNames", "if !insert", "找到只从 insert 进入的遍历，确认普通更新里的 name 仍是字面断言，不能被改成另一个标识。"},
		{"把层文件所在目录当原点", "dirname", "path.Join(path.Dir", "将同名的相对文件写在两份不同目录的补丁里，从 dirname 的结果推导每个插件实际指向的位置。"},
		{"交给 URL 编码器", "pathToFileURL", "u := url.URL", "检查绝对路径与相对路径共用的转换出口。把文件名换成带井号的版本，区分文件名中的字符与 URL 片段。"},
	}},
	"changeset": {[]string{"same", "undo", "back"}, [3]launchStep{
		{"保存层开始时的状态", "applyEntryPatches", "before := price", "看原版先跑完整列表再为每个前缀建立副本。组配置里的数组可能被后续插入修改，直接复用会污染旧快照。"},
		{"等到本层结束再比较", "snapshot", "for _, value := range edits", "把两次写入放到同一个文件里，观察前缀只增加一层，层内中间值不会产生两条来源说明。"},
		{"只记录可观察变化", "patchedBy", "if price != before", "沿着顶层下标比较序列化结果，看到原版如何区分新插入、已有行变化以及同值覆盖三种情况。"},
	}},
	"originruns": {[]string{"split", "last", "empty"}, [3]launchStep{
		{"保留一段尚未交付的行", "flush", "var runs", "从空段开始看 flush 的两个提前返回条件，推导为什么空配置不产生没有内容的来源标题。"},
		{"先组合完整标签再判断相邻", "currentLabel", "if last >= 0", "比较首次来源和后续改写者两部分。即使最初来自同一个包，补丁履历不同的两行也要另起一段。"},
		{"收好最后一段再结束", "group.push", "return runs", "尾部不会再遇到下一次标签切换，检查循环结束处的显式刷新，再核对输出顺序与输入一致。"},
	}},
	"pathdefault": {[]string{"cwd", "office", "data"}, [3]launchStep{
		{"找到工作目录默认值", "process.cwd", "case \"cwd\"", "从本地文件系统的配置声明定位进程工作目录，换一个启动位置再导出，留意文件默认位置跟着移动。"},
		{"为输出目录选择正确的根", "outputDirectory", "case \"office\"", "检查文档工具声明里的 dshHomePath，固定工作目录单独更换 DSH_HOME，观察默认输出目录随之变化。"},
		{"分清声明注解和实际执行", "annotations.default", "if len(marker) != 1", "在投影器中追踪默认值成为注解的条件。导出阶段记录它的含义，运行时是否填充还要回到插件读取逻辑。"},
	}},
	"filestack": {[]string{"share", "cycle", "absent"}, [3]launchStep{
		{"只拦住当前分支的回环", "ancestors", "if !present", "跟到对规范路径的祖先集合检查。文件没有落盘时还要单独看 initial 分支，不能把找不到文件一概视为空数组。"},
		{"离开文件时撤销入栈", "ancestors.delete", "defer delete", "注意 finally 同时覆盖成功和抛错，第二个分店访问相同文件时不应该看到前一个分支残留的状态。"},
		{"走完不受影响的分支", "walk", "for _, child := range children", "先为当前路径建立结果再验证元数据，局部失败后继续下一个位置，读回可用项和对应的诊断。"},
	}},
	"configref": {[]string{"reuse", "absent", "unknown"}, [3]launchStep{
		{"先区分插件是否可识别", "configOf", "hasConfig, known :=", "对比插件加载失败与成功但没有 Config 的处理。两者都可能没有专用定义，却只有前者需要报告错误。"},
		{"复用第一次生成的定义", "projections.get", "if _, seen :=", "从原生声明对象查映射，再看首次命中时如何按已生成数量分配 config 编号，避免同一声明重复投影。"},
		{"保留引用也保留限制", "limitations", "result = append", "即使得到 configRef，投影限制仍可能令该项成为 partial。按所在路径留下提示，调用者才知道哪里要复查。"},
	}},
	"dormant": {[]string{"active", "off", "force", "expr"}, [3]launchStep{
		{"先检查组的硬性约束", "groupRule", "if group", "先读独立的 group 条件。只要 group 为真就要求出现 config 列表，插件停用也不能解除结构约束。"},
		{"判断停用能否省略配置", "dormant", "if disabled", "沿 disabled、表达式和非强制组这几个条件，确认缺少 disabled 字段本身不会被当成停用。"},
		{"把必填和内容合法拆开", "requiredConfigs", "return required", "比较普通插件与树载体在停用时的校验分支。可以省略某个字段，不代表显式传入的任意内容都合法。"},
	}},
	"patchscope": {[]string{"hit", "old", "insert"}, [3]launchStep{
		{"先找最后一次出现的目标", "indexTargets", "for i := len(rows) - 1", "沿深度优先次序查看同一 ID 被覆盖或删除的情况，核对组子项与独立 include 子树的可见边界。"},
		{"再核对插件身份", "target.name", "if current.Name ==", "原版把插入排除在更新之外，未写名称、空名称和匹配的名称才能进入目标配置的条件分支。"},
		{"命中才套用目标定义", "configRef", "return current.Ref", "沿引用追到对应 $defs。没有匹配时这条专用规则不生效，但通用补丁结构仍由同一文档校验。"},
	}},
	"schemaexit": {[]string{"ok", "warn", "partial"}, [3]launchStep{
		{"先算清楚文档是否完整", "complete", "doc :=", "分别找出错误诊断、受限条目与同名多种声明对完整性的影响。单条普通警告不必然导致失败。"},
		{"保持标准输出可解析", "stdoutWrite", "json.NewEncoder", "查看原版如何临时重定向插件导入时的输出，又如何在 finally 恢复原通道，保证只写出一份 JSON。"},
		{"交付诊断和退出状态", "exitCode", "if !complete", "检查每条诊断的位置如何出现在标准错误中，再看已经打印文档之后为什么仍可能设置退出码为一。"},
	}},
}

func (d *example) launcherExample(mode string) error {
	scenario, ok := launchScenarios[d.Sample]
	observe := launchObservations
	if !ok {
		scenario, ok = pluginCommandScenarios[d.Sample]
		observe = pluginCommandObservations
	}
	if !ok {
		scenario, ok = mountedScenarios[d.Sample]
		observe = mountedObservations
	}
	if !ok {
		scenario, ok = listingScenarios[d.Sample]
		observe = listingObservations
	}
	if !ok {
		scenario, ok = editorScenarios[d.Sample]
		observe = editorObservations
	}
	if !ok {
		scenario, ok = desktopScenarios[d.Sample]
		observe = desktopObservations
	}
	if !ok {
		return errors.New("unknown launcher scenario")
	}
	if mode == "" {
		mode = scenario.modes[0]
	}
	if !slices.Contains(scenario.modes, mode) {
		return errors.New("unknown launcher mode")
	}
	input, decision, result := observe(d.Sample, mode)
	d.Input = input
	labels := [3]string{"input", "decision", "result"}
	values := [3]string{input, decision, result}
	for i, step := range scenario.steps {
		d.add(labels[i], step.title, step.symbol, step.anchor, step.note, values[i])
	}
	return nil
}

// Each scenario runs the same public Go function that the reader edits.
// The middle observation exposes either a decision input or a side effect.
func launchObservations(sample, mode string) (input, middle, result string) {
	switch sample {
	case "argprefix":
		words := []string{"--patch=a.yml", "--patch", "b.yml", "--json", "--", "--dump-config"}
		if mode == "value" {
			words = []string{"--patch", "--help", "查价"}
		}
		if mode == "empty" {
			words = []string{"--patch"}
		}
		p, tail, ok := learn.ArgumentPrefix(words)
		input = strings.Join(words, " ")
		middle = fmt.Sprint("启动器收到 ", p)
		if !ok {
			result = "拒绝缺值"
		} else {
			result = fmt.Sprint("留给应用 ", tail)
		}
	case "dumpchoice":
		modes := []string{"schema", "schema"}
		patches, args := 0, 0
		switch mode {
		case "mix":
			modes[1] = "effective"
		case "overlay":
			modes, patches = []string{"default"}, 1
		case "app":
			args = 1
		}
		chosen, ok := learn.ChooseDump(modes, patches, args)
		input = fmt.Sprint("请求 ", modes)
		middle = fmt.Sprintf("补丁 %d · 应用词 %d", patches, args)
		result = "拒绝组合"
		if ok {
			result = "选择 " + chosen
		}
	case "profileleaf":
		name := map[string]string{"shop": "shop", "escape": "shop/../other", "reserved": "DeskTop"}[mode]
		input = "选择 " + name
		middle = fmt.Sprintf("含分隔符 %t · 小写 %s", strings.ContainsAny(name, "/\\"), strings.ToLower(name))
		result = "拒绝路径"
		if learn.ProfileLeaf(name) {
			result = "允许选择 " + name
		}
	case "bundleorder":
		name := "headless"
		selected := []string{"base", "web-app", "headless"}
		switch mode {
		case "order":
			selected[0], selected[1] = selected[1], selected[0]
		case "copy":
			name = "shop"
		case "retire":
			selected = []string{"base", "retired", "tax"}
		}
		kept := learn.MigrateBundles(name, selected)
		input = fmt.Sprintf("%s · %v", name, selected)
		middle = fmt.Sprintf("需要写回 %t", !slices.Equal(selected, kept))
		result = fmt.Sprint(kept)
	case "swapback":
		publish, restore := errors.New("发布失败"), errors.New("恢复失败")
		var reason error = publish
		if mode == "done" {
			reason = nil
		}
		checks, writes := 0, 0
		err := learn.FinishSwap(true, reason, func() bool { checks++; return mode == "winner" }, func() error {
			writes++
			if mode == "both" {
				return restore
			}
			return nil
		})
		input = fmt.Sprintf("旧目录已搬走 · 发布成功 %t", reason == nil)
		middle = fmt.Sprintf("检查目标 %d 次 · 已被接管 %t", checks, mode == "winner")
		status := "成功"
		if errors.Is(err, publish) {
			status = "保留发布错误"
		}
		if errors.Is(err, restore) {
			status = "保留两次错误"
		}
		result = fmt.Sprintf("恢复 %d 次 · %s", writes, status)
	case "layerread":
		files := fstest.MapFS{}
		if mode == "empty" {
			files["price.yml"] = &fstest.MapFile{}
		}
		if mode == "invalid" {
			files["price.yml"] = &fstest.MapFile{Data: []byte{0xff}}
		}
		optional := mode != "required"
		data, present, err := learn.ReadLayerFile(files, "price.yml", optional)
		input = fmt.Sprintf("price.yml · 可选 %t", optional)
		middle = fmt.Sprintf("有可交付文本 %t · 读取错误 %t", present, err != nil)
		switch {
		case err != nil:
			result = "读取失败"
		case !present:
			result = "跳过缺席层"
		default:
			result = fmt.Sprintf("交给解析器 %d 字节", len(data))
		}
	case "layerstack":
		local, global := 7, 9
		files := []int{9, 12}
		if mode == "zero" {
			global, files = 0, nil
		}
		if mode == "repeat" {
			files = append(files, 9)
		}
		if mode == "base" {
			files = nil
		}
		prices := learn.StackPrice(5, &local, &global, files, mode == "base")
		input = fmt.Sprintf("包 5 · 配置 %d · 全局 %d · 额外 %v", local, global, files)
		middle = fmt.Sprint("读到的价格 ", prices)
		result = fmt.Sprintf("生效 %d 元", prices[len(prices)-1])
	case "pluginurl":
		name := "./price #1.js"
		if mode == "package" {
			name = "shop/price"
		}
		const path = "/shop/rules/sale.yml"
		input = fmt.Sprintf("%s · 插入 %t", name, mode != "assert")
		middle = "补丁位置 " + path
		result = learn.PluginURL(path, name, mode != "assert")
	case "changeset":
		edits := [][]int{{9}, {9}, {12}}
		if mode == "undo" {
			edits = [][]int{{12, 7}}
		}
		if mode == "back" {
			edits = [][]int{{12}, {7}}
		}
		value, changed := learn.TracePrice(7, edits...)
		input = fmt.Sprint("原价 7 · 分层写入 ", edits)
		middle = fmt.Sprintf("共 %d 层，%d 层结束时有变化", len(edits), len(changed))
		result = fmt.Sprintf("现价 %d · 变化层 %v", value, changed)
	case "originruns":
		labels := []string{"A", "A", "B", "A"}
		if mode == "last" {
			labels = []string{"A", "B", "B"}
		}
		if mode == "empty" {
			labels = nil
		}
		runs := learn.SourceRuns(labels)
		input = fmt.Sprint("原顺序 ", labels)
		middle = fmt.Sprintf("%d 行 · %d 个来源标题", len(labels), len(runs))
		result = fmt.Sprint(runs)
	case "pathdefault":
		marker := map[string]string{"$dshDefault": mode}
		if mode == "data" {
			marker["$dshDefault"] = "cwd"
			marker["tag"] = "price"
		}
		input = fmt.Sprint("声明 ", marker)
		middle = "工作目录 /cart · 配置根目录 /lab"
		var ok bool
		result, ok = learn.SchemaDefault(marker, "/lab", "/cart")
		if !ok {
			result = "保留原对象"
		}
	case "filestack":
		files := map[string][]string{"店": {"东", "西"}, "东": {"价"}, "西": {"价"}, "价": nil}
		if mode == "cycle" {
			files["东"] = []string{"店"}
		}
		if mode == "absent" {
			delete(files, "东")
		}
		seen, ok := learn.WalkFiles(files, "店")
		input = fmt.Sprint("引用表 ", files)
		middle = fmt.Sprintf("访问价格表 %d 次", strings.Count(strings.Join(seen, ""), "价"))
		result = fmt.Sprintf("完整 %t · %v", ok, seen)
	case "configref":
		names := []string{"quote", "quote"}
		if mode == "absent" {
			names[0] = "agent"
		}
		if mode == "unknown" {
			names[0] = "other"
		}
		registry := map[string]bool{"quote": true, "agent": false}
		refs, ok := learn.ConfigRefs(names, registry)
		input = fmt.Sprint("插件 ", names)
		middle = fmt.Sprint("已知声明 ", registry)
		result = fmt.Sprintf("%v · 完整 %t", refs, ok)
	case "dormant":
		group, expr := mode == "force", mode == "expr"
		off := mode == "off" || group
		input = fmt.Sprintf("声明必填 · group=%t", group)
		middle = fmt.Sprintf("停用 %t · 停用表达式 %t", off, expr)
		result = "允许省略 config"
		if learn.NeedsConfig(true, group, off, expr) {
			result = "必须提供 config"
		}
	case "patchscope":
		bindings := []learn.PatchBinding{{ID: "price", Name: "old", Ref: "config0"}, {ID: "price", Name: "quote", Ref: "config1"}}
		assertion := "quote"
		if mode == "old" {
			assertion = "old"
		}
		input = fmt.Sprint("同一 ID 的两行 ", bindings)
		middle = fmt.Sprintf("断言 %s · 插入 %t", assertion, mode == "insert")
		key := learn.PatchReference(bindings, "price", assertion, mode == "insert")
		result = "跳过专用规则"
		if key != "" {
			result = "采用 " + key
		}
	case "schemaexit":
		var out, diag bytes.Buffer
		note := map[string]string{"warn": "跳过未命中的覆盖", "partial": "投影受限"}[mode]
		code := learn.WriteSchemaStatus(&out, &diag, mode != "partial", note)
		input = fmt.Sprintf("声明完整 %t · 提示 %q", mode != "partial", note)
		middle = strings.TrimSpace(out.String())
		result = fmt.Sprintf("退出 %d · 诊断 %d 条", code, bytes.Count(diag.Bytes(), []byte("\n")))
	}
	return
}
