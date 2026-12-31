package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) plugintoolExample(mode string) error {
	modes := map[string][]string{
		"checkaccess": {"allow", "next", "cancel", "full"},
		"pluginpage":  {"first", "tail", "far", "bad"},
		"toolview":    {"plugin", "bundle", "nested"},
		"twoerrors":   {"miss", "unknown", "valid"},
		"nextaction":  {"startup", "override", "space", "unknown"},
		"storedesk":   {"saved", "bundle", "new", "reopen"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown plugintool mode")
	}
	switch d.Sample {
	case "checkaccess":
		d.checkaccessExample(mode)
	case "pluginpage":
		d.pluginpageExample(mode)
	case "toolview":
		d.toolviewExample(mode)
	case "twoerrors":
		d.twoerrorsExample(mode)
	case "nextaction":
		d.nextactionExample(mode)
	case "storedesk":
		d.storedeskExample(mode)
	}
	return nil
}

func (d *example) checkaccessExample(mode string) {
	permission, answer := "read-only", "allowed-once"
	if mode == "next" {
		answer = ""
	} else if mode == "cancel" {
		answer = "cancelled"
	} else if mode == "full" {
		permission = "danger-full-access"
		answer = ""
	}
	d.Input = "调用 list_plugins"
	decision := learn.ManageAccess(permission, answer)
	label := answer
	if label == "" {
		label = "未回答"
	}
	d.add("attempt", "看工具请求", "approveEscalation", "func ManageAccess", "每次查清单都要经过权限判断，前一轮查过并不能说明这一次也能访问宿主管理器。", d.Input)
	d.add("mode", "读取会话当前模式", "effectiveMode", "if mode == \"danger-full-access\"", "判断已有权限是否满足管理操作，满足时没有审批往返，限制模式需要等待本次回答。", permission)
	d.add("answer", "拿到本次的决定", "outcome", "switch answer", "审批状态属于这次调用。把下一次查询的回答留空，就能观察到它仍要再次申请。", label)
	d.add("decide", "判断可否访问", "outcome", "case \"allowed-once\"", "只有已有权限或这次被允许才能继续。拒绝、取消或没人回答时都不会执行管理动作。", decision)
}

func (d *example) pluginpageExample(mode string) {
	offset, limit := 0, 2
	switch mode {
	case "tail":
		offset = 4
	case "far":
		offset = 7
	case "bad":
		limit = 0
	}
	d.Input = fmt.Sprintf("总数 5，起点 %d，页长 %d", offset, limit)
	start, end, next, ok := learn.InventoryCut(5, offset, limit)
	span, after := "不取清单", "参数错误"
	if ok {
		span = fmt.Sprintf("[%d, %d)", start, end)
		after = "结束"
		if next >= 0 {
			after = fmt.Sprint(next)
		}
	}
	d.add("args", "读调用参数", "offset", "func InventoryCut", "起点从零开始，页长表示最多要几行。先标明总数是五，随后每一页都按相同规则取。", d.Input)
	d.add("bound", "计算半开区间", "Number.isInteger", "start = min(total, offset)", "负偏移和非法页长提前返回。合法起点越过末尾时把起止都收在末尾，得到空页。", span)
	d.add("cursor", "决定是否继续", "nextOffset", "if end < total", "右边界比总数小才有下一页。右边界等于总数时，回给模型的下一页位置应为空。", after)
}

func (d *example) toolviewExample(mode string) {
	keys := []string{"entryId", "meta"}
	if mode == "bundle" {
		keys = []string{"name", "meta", "update", "listedByDefault", "rows"}
	} else if mode == "nested" {
		keys = []string{"rowId", "meta"}
	}
	d.Input = strings.Join(keys, " ")
	kind := "插件"
	if mode == "bundle" {
		kind = "包"
	} else if mode == "nested" {
		kind = "声明行"
	}
	visible := learn.VisiblePluginKeys(keys, mode == "bundle")
	d.add("row", "选中一条公开记录", "listPlugins", "func VisiblePluginKeys", "输入已经经过宿主公开字段检查。这里再减去仅供管理界面使用的内容，保留下一次操作所需的名字。", d.Input)
	d.add("shape", "识别包与声明行", "listedByDefault", "if bundle &&", "检查当前这一层是否是包。包的额外标志可以省略，声明行只需继续过滤通用元数据。", kind)
	d.add("send", "检查模型最终可见字段", "declared", "visible = append", "先复制再发给模型，宿主仍可能要展示原清单。切换到声明行，确认不会通过内层把元数据带出。", strings.Join(visible, " "))
}

func (d *example) twoerrorsExample(mode string) {
	target := "include:stock"
	value := false
	enabled := &value
	known := true
	if mode == "miss" {
		enabled = nil
	}
	if mode == "unknown" {
		target = "include:missing"
		known = false
	}
	d.Input = target
	flag := "false，明确停用"
	if enabled == nil {
		flag = "没有提供 enabled"
	}
	outcome := learn.ManagementReply(target, enabled, known)
	d.add("args", "检查字段是否存在", "ToolArgsError", "if target == ", "开关可以明确等于假，也可能根本没有提供。用指针保留这个区别，避免漏传时误停插件。", flag)
	d.add("find", "取目标的完整标识", "unknown-plugin", "if !known", "参数完整才向管理器查找准确标识。若上一步没有开关，下面的名字只展示输入，不发起管理调用。", d.Input)
	d.add("reply", "确认返回层次", "withNextStep", "return \"disable\"", "漏掉参数是工具级错误。目标找不到时管理器已接收请求，模型要读回执中的错误码。", outcome)
}

func (d *example) nextactionExample(mode string) {
	status, code, kind := "restart-required", "", ""
	switch mode {
	case "override":
		status = "overridden"
	case "space":
		status, code, kind = "failed", "operation-error", "disk-full"
	case "unknown":
		status, code = "failed", "unknown-plugin"
	}
	d.Input = status
	detail := code + " " + kind
	if code == "" {
		detail = "根据应用状态说明"
	}
	reply := learn.ManagerAdvice(status, code, kind)
	d.add("status", "先看应用状态", "application", "switch application", "本次操作保存了数据，运行中的工具仍有可能维持原样。先读回执的应用状态再决定回复。", d.Input)
	d.add("why", "选择可解释的诊断", "restartReason", "case \"restart-required\"", "需要重启时说明实例仍在运行。发生管理失败时继续看具体错误及安装命令的失败类别。", detail)
	d.add("hint", "给出下一步", "FAILURE_STEPS", "if code == \"operation-error\"", "当管理器只知道操作失败，再用安装阶段的错误细化建议。已有明确原因时避免被无关诊断带偏。", reply)
}

func (d *example) storedeskExample(mode string) {
	actions := []string{"disable-plugin"}
	if mode != "saved" {
		actions = append(actions, "enable-bundle")
	}
	if mode == "new" || mode == "reopen" {
		actions = append(actions, "restart")
	}
	if mode == "reopen" {
		actions = append(actions, "enable-plugin", "restart")
	}
	d.Input = strings.Join(actions, " → ")
	selected, row, live := learn.PluginCounter(actions)
	state := func(v bool) string {
		if v {
			return "开"
		}
		return "关"
	}
	d.add("lookup", "从库存行开始", "setPluginEnabled", "case \"disable-plugin\"", "从清单中获得库存条目后，先写行覆盖。这里列出整组动作，逐次切换情景观察状态差别。", d.Input)
	d.add("bundle", "查看包选择", "setBundleEnabled", "case \"enable-bundle\"", "重复选择一个已经启用的包不会清除行覆盖。先分开记录包和条目，避免只看包的开关。", "包"+state(selected)+"，行"+state(row))
	d.add("restart", "比较当前实例", "previous", "live = selected && enabled", "当前配置不启用热重载。重启才把磁盘中的两层选择重新计算为实例状态，旧进程继续使用原状态。", "包"+state(selected)+"，行"+state(row)+"，实例"+state(live))
}
