package main

import (
	"fmt"

	"dsh-lesson/learn"
)

var desktopScenarios = map[string]launchScenario{
	"appsection": {[]string{"full", "nojob", "backend", "card"}, [3]launchStep{
		{"引用规则在哪挂上", "installPrompt", "if !off[\"file-reference-local\"]", "文件引用插件按 Agent 安装说明。看说明标识和所在位置，别误把文字当成读取文件的操作。"},
		{"工具还依赖宿主服务", "registerScheduleTools", "if !off[\"tool-schedule\"]", "原版要先取得 schedule 服务，创建和编辑才共享相同指导。一次判断应同时考虑哪两个组件？"},
		{"交付规则单独注册", "FILE_REFERENCE_PROMPT", "if !off[\"deliverable-file-references\"]", "这段说明在系统提示中的排序单独指定。观察禁用它是否应该影响其他文件读取能力。"},
	}},
	"appskills": {[]string{"both", "quiet", "plugins", "office"}, [3]launchStep{
		{"先列出本地技能", "registerProvider", "names := []string{\"文档\"}", "原版 Office 独立列出资源目录、调用权限和来源。找出缺一项资源时如何报告完整性。"},
		{"判断推荐功能是否开放", "skillProvider", "if !cards || off[\"action-cards\"]", "卡片服务在 list 时读取实时开关。注意列表为空与没有注册提供方的生命周期差异。"},
		{"按提供方分别注册", "registerOfficialPluginsSkill", "if !off[\"plugin-recommendations\"]", "插件推荐会注册自己的技能和操作类型。把插件行停用与关闭所有推荐分开实验。"},
	}},
	"apptime": {[]string{"step", "turn", "restart", "again"}, [3]launchStep{
		{"确定哪些字段属于一轮", "lastTurnInjectionTime", "case \"start\", \"end\":", "观察跨轮状态、当前轮和已进入会话的时区在回合切换时哪些被保留。"},
		{"识别时间消息", "lastInjectionTime", "if e.Kind == \"clock\"", "原版把时间快照保存为带特定来源的 user/message，普通用户输入不能冒充时间提醒。"},
		{"工具完成只更新消息时间", "lastMessageTime", "case \"answer\", \"result\":", "最后一次消息可能来自助手或工具。跟着三个字段逐一判断，工具结果会推迟下一次时间提示吗？"},
	}},
	"appzone": {[]string{"exact", "mixed", "early", "back"}, [3]launchStep{
		{"确定是否需要新快照", "refreshIntervalMs", "if last > 0", "在比较时间差之前找出 now 不早于上次的条件。时钟倒退为何不会造成长时间沉默？"},
		{"合并已进入和即将进入的时区", "deriveBrowserTimeZoneContext", "zones := map[string]bool{}", "分别找到已经提交的时区和这次决定中的消息。相同地区的重复报告不会造成冲突。"},
		{"区分显示时区和用户意图", "renderBrowserTimeZoneContext", "if len(zones) == 1", "冲突时仍可显示宿主时间，但要保留提醒用户澄清的文字。只有一个时区才足以解释未注明地区的日期。"},
	}},
	"appschema": {[]string{"directory", "inactive", "other", "beyond"}, [3]launchStep{
		{"先看实例状态", "liveConfig", "if r.Off", "从树节点、停用实例到可用声明，跟踪返回分支。包有配置声明不保证当前实例已经启动。"},
		{"只挑允许公开的字段", "listing", "row := DeskRowInfo{", "原版目录只取身份和状态。比较完整运行对象和目录对象，哪些信息完全没有流向工具结果？"},
		{"筛选后再切页", "queryLiveConfig", "return out[start:end], len(out)", "注意筛选、slice 和 total 的先后。entry 查询对比 name 查询究竟用哪个标识？"},
	}},
	"apptypes": {[]string{"circle", "direct", "similar", "again"}, [3]launchStep{
		{"选择精确的接口", "queryServiceApi", "queue := append", "比较服务目录与精确查询。后者从哪些方法签名提取类型？描述文本会不会成为入口？"},
		{"沿引用继续展开", "referencedTypeClosure", "if seen[key]", "留意原版何时标记、何时展开声明和停止。画一条回到起点的边，证明循环会停。"},
		{"事件也能共用依赖收集器", "queryEventApi", "for _, d := range catalog", "同一收集器也能从单个事件签名出发。核对精确查询所需的类型与整个目录有何区别。"},
	}},
	"appinspect": {[]string{"missing", "method", "input", "target", "ok"}, [3]launchStep{
		{"先选择提供方和方法", "registration", "if provider != \"Config\"", "观察 query 查注册表、选择方法、调用提供方前三段的顺序。未知提供方会不会执行用户输入？"},
		{"在调用之前检查声明", "validateInput", "key, valid := value.(string)", "读 validateJsonSchemaValue 的参数，观察为什么额外字段会在进入具体服务前就被拒绝。"},
		{"保留提供方自己的错误", "INSPECT_TARGET_NOT_FOUND", "if state, ok := available[key]", "查找已声明但当前没有的条目，比较通用执行异常和带目标错误码的 InspectError。"},
	}},
	"apppresent": {[]string{"valid", "missing", "link", "cancel"}, [3]launchStep{
		{"先确认这一批能被接受", "maxFiles", "if len(names) == 0", "原版先确认会话和开放回合，再检查文件数量上限。它与描述里建议的数量是否相同？"},
		{"先准备待交付的路径", "pending", "if kinds[name] != \"file\"", "对比 lstat、resolve 和 stat 的职责。整个循环之后才有 pending 记录，哪个分支能阻止留下前缀？"},
		{"只发布完整的成功结果", "deliverables/presented", "publish(staged)", "找到 pending 的取出和删除。工具结果被复核改成失败时，交付事件还会出现吗？"},
	}},
}

func desktopObservations(sample, mode string) (input, middle, result string) {
	switch sample {
	case "appsection":
		key := map[string]string{"nojob": "tool-schedule", "backend": "schedule", "card": "deliverable-file-references"}[mode]
		input = "同一模型 · SDK 应用"
		middle = "全部已启用"
		off := map[string]bool{}
		if key != "" {
			off[key] = true
			middle = "关闭 " + key
		}
		result = fmt.Sprintf("保留 %v", learn.SelectGuides(off))

	case "appskills":
		cards := mode != "quiet"
		off := map[string]bool{"plugin-recommendations": mode == "plugins", "skill-office": mode == "office"}
		input = "启动时有四个候选"
		middle = fmt.Sprintf("推荐总开关 %t · 插件来源关闭 %t · 办公来源关闭 %t", cards, off["plugin-recommendations"], off["skill-office"])
		result = fmt.Sprintf("目录 %v", learn.MenuSkills(cards, off))

	case "apptime":
		rows := []learn.DeskFact{{Kind: "start", At: 10}, {Kind: "user", At: 11}, {Kind: "clock", At: 12}, {Kind: "result", At: 18}}
		var c learn.DeskClock
		if mode == "turn" {
			rows = append(rows, learn.DeskFact{Kind: "end", At: 19}, learn.DeskFact{Kind: "start", At: 20})
		}
		if mode == "again" {
			rows = append(rows, learn.DeskFact{Kind: "clock", At: 22})
		}
		input = "第 12 秒注入时间，第 18 秒工具返回"
		middle = "按提交顺序读取事件"
		if mode == "restart" {
			c = learn.WatchDeskClock(c, rows[:3])
			rows = rows[3:]
			middle = "从第 12 秒的投影继续回放"
		}
		c = learn.WatchDeskClock(c, rows)
		result = fmt.Sprintf("消息 %d · 采样 %d · 本轮 %d", c.Message, c.Sample, c.InTurn)

	case "appzone":
		last, now := 100, 700
		prior := []string{"Asia/Shanghai"}
		fresh := []string{"Asia/Shanghai"}
		switch mode {
		case "mixed":
			fresh = []string{"UTC"}
		case "early":
			now = 699
		case "back":
			now = 55
			prior = nil
			fresh = nil
		}
		input = fmt.Sprintf("上次 %d 秒 · 当前 %d 秒 · 间隔 600 秒", last, now)
		middle = fmt.Sprintf("已提交 %v · 本步 %v", prior, fresh)
		zone, send, ask := learn.ChooseDeskZone(now, last, 600, prior, fresh)
		switch {
		case !send:
			result = "本步沿用旧提示"
		case ask:
			result = "按 " + zone + " 显示，先询问"
		default:
			result = "采用 " + zone
		}

	case "appschema":
		rows := []learn.DeskRow{{ID: "timer", Package: "clock"}, {ID: "front", Package: "file", Declared: true}, {ID: "back", Package: "file", Declared: true, Off: true}}
		pkg, offset := "file", 0
		switch mode {
		case "inactive":
			offset = 1
		case "other":
			pkg = "clock"
		case "beyond":
			offset = 2
		}
		input = "门店装有 3 行，其中 file 有 2 个实例"
		middle = fmt.Sprintf("包 %s · 偏移 %d · 限制 1 个", pkg, offset)
		items, total := learn.ListDeskRows(rows, pkg, offset, 1)
		result = fmt.Sprintf("共 %d 项 · ", total)
		if len(items) == 0 {
			result += "无更多记录"
		} else {
			result += items[0].ID + " " + items[0].State
		}

	case "apptypes":
		types := []learn.DeskType{{Name: "Line", Refs: []string{"Order", "Money"}}, {Name: "Currency"}, {Name: "Money"}, {Name: "Order", Refs: []string{"Line"}}}
		roots := []string{"Order"}
		switch mode {
		case "direct":
			roots = []string{"Money"}
		case "similar":
			roots = []string{"MoneyExtra"}
		case "again":
			roots = []string{"Line", "Order", "Money"}
		}
		input = fmt.Sprintf("从签名抽出 %v", roots)
		middle = "Order → Line，Line → Order 和 Money"
		result = fmt.Sprintf("返回 %v", learn.TypeShelf(types, roots...))

	case "appinspect":
		provider, method := "Config", "listConfigs"
		var value any = "include:present"
		switch mode {
		case "missing":
			provider = "Settings"
		case "method":
			method = "list"
		case "input":
			value = 7
		case "target":
			value = "missing"
		}
		input = provider + "." + method
		middle = fmt.Sprintf("指定条目 %v，类型 %T", value, value)
		result = learn.InspectDesk(provider, method, value, map[string]string{"include:present": "schema"})

	case "apppresent":
		kinds := map[string]string{"price": "file", "receipt": "file"}
		if mode == "missing" {
			delete(kinds, "receipt")
		}
		if mode == "link" {
			kinds["receipt"] = "link"
		}
		input = "依次提交 price、receipt"
		middle = fmt.Sprintf("第二项类型 %q · 复核通过 %t", kinds["receipt"], mode != "cancel")
		result = "没有交付"
		learn.PresentDesk([]string{"price", "receipt"}, kinds, mode != "cancel", func(batch []string) { result = fmt.Sprintf("交付 %v", batch) })
	}
	return
}
