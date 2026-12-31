package main

import (
	"fmt"
	"strings"

	"dsh-lesson/learn"
)

var mountedScenarios = map[string]launchScenario{
	"appshape": {[]string{"shop", "sdk", "reverse", "mixed"}, [3]launchStep{
		{"从店名找到清单", "prepareProfile", "func LaunchTarget", "原版把名称交给配置加载器。先分清初始化时选择的模板和以后每次启动实际读取的清单。"},
		{"保留内置顺序", "bundles", "host = append", "按原顺序标出每个被查找的包。想一想为什么课程识别宿主时可以筛选，应用补丁时还必须回到完整列表。"},
		{"选择实际宿主", "startedBundles", "if len(host) == 2", "原版从已经接纳的层生成 startedBundles，再启动整棵树。课程这里只能选择已有实现的应用入口。"},
	}},
	"wholelayer": {[]string{"broken", "fixed", "missing"}, [3]launchStep{
		{"列出补丁顺序", "bundlePatchFiles", "for _, pkg := range list", "单个路径与路径数组统一成列表。读取前就能知道一个包承诺了几份文件。"},
		{"读到第二份坏文件", "loadOverlayPatches", "row, ok := read(file)", "跟进必需补丁的文件读取和语法解析，确定抛错时第一个文件的值还停在谁手中。"},
		{"一次性交给宿主", "skippedBundles", "active = append", "在 flatMap 和 layers.push 之间画一条线。若前一步出错，原版只把这个包记入跳过列表。"},
	}},
	"bootdata": {[]string{"mutate", "expression", "insert", "bool"}, [3]launchStep{
		{"看清数据的形状", "parsePatchList", "if len(row) != 2", "原版先验证补丁列表和每一项，课程再限定可接受的数据形状。哪些字段会要求新增运行时代码？"},
		{"认清这一轮的输入", "readBundlePatches", "flag, valid := value.(bool)", "找出携带 initialProfile 与省略它时的两条取值路径，判断什么时候允许重新读取磁盘。"},
		{"交付独立副本", "readProfilePatches", "copyOf[key] = flag", "原版克隆将要组合的补丁。把源值从 false 改为 true，再检查已经交给启动器的值会不会跟着改变。"},
	}},
	"slotdelta": {[]string{"early", "late", "mismatch", "reset"}, [3]launchStep{
		{"目标何时出现", "readProfilePatches", "if step.Base && step.Create", "跟踪四组补丁的输入顺序。若某一层修改的目标还没有被创建，这条修改会一直等待吗？"},
		{"命中身份才修改", "composeEntries", "if target == \"\"", "跟进 applyEntryPatches 的调用，区分 id 查找与 name 断言，再看传入的警告如何被收集。"},
		{"对照两个最终值", "snapshot", "return baseline, effective", "原版导出会对不同长度的补丁前缀做快照。课程启动还会分别计算内置树和完整树，用来提取有效改动。"},
	}},
	"fixedhome": {[]string{"plain", "packed", "other", "codec"}, [3]launchStep{
		{"先找到存储行", "Config", "if id != \"sessions\"", "原版持久化插件接收根目录和压缩选项。对照两套模板，区分行的 id 与它们共同使用的实现包。"},
		{"由宿主选择目录", "dshHomePath", "if root !=", "沿着 dshHomePath 读到 resolveDshHome。课程只比较一个固定的目录引用，绝不解释任意输入表达式。"},
		{"看实际落盘的后缀", "generationLogFilename", "return codec, true", "定位生成日志文件名的位置。决定编码之后，再去会话目录检查物理文件名，避免只看导出配置。"},
	}},
	"flagrow": {[]string{"stop", "replace", "open"}, [3]launchStep{
		{"留意开关有没有出现", "bundlePatches", "if patch.Disabled != nil", "原版编辑器先从已有补丁中寻找匹配的目标。分清省略 disabled 和写入 false 的不同含义。"},
		{"只替换配置字段", "applyEntryPatches", "if patch.Config != nil", "原版把各层送入同一套补丁算法。检查第二层替换 config 时有没有顺便说要清除 disabled。"},
		{"最后判断是否启用", "enabledEntry", "return config, disabled", "沿原版的启用判断寻找 disabled 的读取点。解释为什么只有配置内容还不足以断定工具已经注册。"},
	}},
	"mountedfiles": {[]string{"none", "empty", "closed", "read"}, [3]launchStep{
		{"确认默认值的来源", "Config", "if config == nil", "先读文件插件的布尔开关默认值，再看最小 SDK 模板显式写入了哪些 false。两者在哪一步生效？"},
		{"区分缺失和显式关闭", "resolveConfig", "if flag, set := config[key]", "省略开关时查看插件自己的默认值。另找出 applyPatch 为什么会在缺失时跟随 edit。"},
		{"实际注册可见工具", "applyWriteTool", "offered = append", "追踪 read_image 依赖的附件存储和写工具的注册条件，确认注册前还有哪些开关必须成立。"},
	}},
	"missingwrite": {[]string{"refused", "removed", "replaced", "active"}, [3]launchStep{
		{"核对本步声明", "toolStep", "admitted := offered[name]", "原版在根注册表查到定义之后还要检查本步声明。仅凭模型发来的工具名能否获得调用资格？"},
		{"检查当前定义身份", "capturedDefinition", "if admitted == nil", "原版在执行前重新解析定义，并比较对象身份。试试撤下一个工具之后再放回同名的另一份实现。"},
		{"拦截还是执行", "ToolNotFoundError", "return admitted.Run(), true", "跟进 UNKNOWN_TOOL 的构造。把正常回调被调用一次和失败回调一次也没被调用分开验收。"},
	}},
}

// Drive the same exported Go functions used by the isolated exercises.
func mountedObservations(sample, mode string) (input, middle, result string) {
	switch sample {
	case "appshape":
		list := []string{"base", "stock", "headless"}
		switch mode {
		case "sdk":
			list = []string{"stock", "sdk-minimal"}
		case "reverse":
			list = []string{"headless", "base"}
		case "mixed":
			list = append(list, "web-app")
		}
		input = fmt.Sprintf("shop 的启用列表 %v", list)
		host := learn.LaunchTarget(list)
		middle = "stock 仍参与修改配置。识别应用时只核对内置包的顺序。"
		result = "拒绝启动"
		if host != "" {
			result = "启动 " + host
		}
	case "wholelayer":
		list := []learn.PackageUnit{
			{Name: "stock", Files: []string{"one"}},
			{Name: "sale", Files: []string{"two", "three"}},
			{Name: "last", Files: []string{"four"}},
		}
		files := map[string]string{"one": "read", "two": "write", "three": "read_image", "four": "edit"}
		switch mode {
		case "broken":
			delete(files, "three")
		case "missing":
			delete(files, "two")
		}
		input = "stock(one) → sale(two, three) → last(four)"
		var visited []string
		active, skipped := learn.ReadyLayers(list, func(path string) (string, bool) {
			row, ok := files[path]
			if !ok {
				path += "×"
			}
			visited = append(visited, path)
			return row, ok
		})
		middle = fmt.Sprintf("实际读取 %v", visited)
		result = fmt.Sprintf("生效 %v · 跳过 %v", active, skipped)
	case "bootdata":
		fields := map[string]any{"read": true, "write": mode == "bool"}
		row := map[string]any{"id": "tool-fs", "config": fields}
		switch mode {
		case "insert":
			row["insert"] = []any{}
		case "expression":
			fields["write"] = map[string]any{"__jsExpr": "flag"}
		}
		input = fmt.Sprintf("送检 %v", row)
		frozen, ok := learn.SnapshotTool(row)
		middle = fmt.Sprintf("通过字段检查 %t", ok)
		if mode == "mutate" {
			fields["write"] = true
			middle += "，随后源文件改成 write=true"
		}
		result = "拒绝交付"
		if ok {
			result = fmt.Sprintf("启动副本 write=%t", frozen["write"])
		}
	case "slotdelta":
		create := learn.SlotStep{Base: true, Create: true, Name: "fs", Config: "all"}
		change := learn.SlotStep{Config: "read"}
		steps := []learn.SlotStep{create, change}
		input = "创建 fs(all) → 修改为 read"
		switch mode {
		case "early":
			steps = []learn.SlotStep{change, create}
			input = "修改为 read → 创建 fs(all)"
		case "mismatch":
			steps[1].Name = "other"
			input = "创建 fs(all) → 用名称 other 断言并修改"
		case "reset":
			steps = append(steps, learn.SlotStep{Base: true, Config: "default"})
			input += " → 内置层重设为 default"
		}
		base, full, changed := learn.SlotDelta(steps)
		middle = "只看内置层得到 " + base + "，按原序加入外部修改后得到 " + full
		result = fmt.Sprintf("内置 %s · 实际 %s · 交付 %t", base, full, changed)
	case "fixedhome":
		id, root, codec := "session-persistence-jsonl", "dshHomePath('sessions')", "none"
		switch mode {
		case "packed":
			id, codec = "sessions", "zstd"
		case "other":
			root = "dshHomePath('other')"
		case "codec":
			codec = "gzip"
		}
		input = fmt.Sprintf("目标 %s · 编码 %s", id, codec)
		middle = "只比较目录引用的文本 " + root
		value, ok := learn.StoreCodec(id, root, codec)
		result = "拒绝交付"
		if ok {
			result = "仅传递 " + value
		}
	case "flagrow":
		on, off, read, write := true, false, "read", "write"
		steps := []learn.FileSwitch{{Disabled: &on, Config: &read}, {Config: &write}, {Disabled: &off}}
		n := map[string]int{"stop": 1, "replace": 2, "open": 3}[mode]
		input = strings.Join([]string{"禁用并设为 read", "只改成 write", "显式启用"}[:n], " → ")
		cfg, disabled := learn.FoldSwitch(steps[:n])
		middle = fmt.Sprintf("第 %d 层写 disabled=%t，写 config=%t", n, steps[n-1].Disabled != nil, steps[n-1].Config != nil)
		result = fmt.Sprintf("配置 %s · 禁用 %t", cfg, disabled)
	case "mountedfiles":
		var cfg map[string]bool
		disabled := mode == "closed"
		if mode == "empty" {
			cfg = map[string]bool{}
		}
		if mode == "read" {
			cfg = map[string]bool{"readImage": false, "write": false}
		}
		input = fmt.Sprintf("最小 SDK · 禁用 %t · 配置未提供 %t", disabled, cfg == nil)
		middle = "沿用模板的 read_image"
		if disabled {
			middle = "跳过整个文件插件"
		} else if cfg != nil {
			middle = fmt.Sprintf("回到插件默认值后应用 %v", cfg)
		}
		result = fmt.Sprintf("声明 %v", learn.FileOffer(disabled, cfg))
	case "missingwrite":
		calls := 0
		read := &learn.BoundAction{Run: func() string { calls++; return "12" }}
		write := &learn.BoundAction{Run: func() string { calls++; return "changed" }}
		offered := map[string]*learn.BoundAction{"read": read}
		current := map[string]*learn.BoundAction{"read": read}
		name := "read"
		middle = "当前还是同一个 read 定义"
		switch mode {
		case "refused":
			name = "write"
			current["write"] = write
			middle = "现在有 write，本步没有声明"
		case "removed":
			delete(current, "read")
			middle = "已声明的 read 被撤下"
		case "replaced":
			current["read"] = &learn.BoundAction{Run: read.Run}
			middle = "名字和回调相同，定义对象已换"
		}
		input = "本步只声明 read，模型要求 " + name
		out, _ := learn.CallOffered(name, offered, current)
		result = fmt.Sprintf("%s · 调用 %d 次", out, calls)
	}
	return input, middle, result
}
