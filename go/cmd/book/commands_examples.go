package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
)

func (d *example) commandsExample(mode string) error {
	modes := map[string][]string{
		"slashline":  {"tab", "wide", "prefix"},
		"cmdscope":   {"cover", "other", "rename", "exact"},
		"queryroute": {"clean", "extra", "permission", "feedback"},
		"cmdpair":    {"late", "early", "open"},
		"feedback":   {"blank", "form", "category", "body"},
		"cmdreceipt": {"host", "wait", "done", "fail"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown commands mode")
	}
	switch d.Sample {
	case "slashline":
		d.slashlineExample(mode)
	case "cmdscope":
		d.cmdscopeExample(mode)
	case "queryroute":
		d.queryrouteExample(mode)
	case "cmdpair":
		d.cmdpairExample(mode)
	case "feedback":
		d.feedbackExample(mode)
	case "cmdreceipt":
		d.cmdreceiptExample(mode)
	}
	return nil
}

func (d *example) slashlineExample(mode string) {
	line := "/goal\t42 "
	if mode == "wide" {
		line = "/goal　42"
	}
	if mode == "prefix" {
		line = " /goal 42"
	}
	d.Input = fmt.Sprintf("%q", line)
	name, args, ok := learn.RawSlash(line)
	result := "未识别"
	if ok {
		result = fmt.Sprintf("%s · %q", name, args)
	}
	d.add("start", "第一个字符必须是斜杠", "parseCommand", "if len(line) < 2", "直接提交原生命令时不能先调用 TrimSpace。否则带前导空格的普通文字也会命中命令。", fmt.Sprintf("首字符 %q", line[0]))
	d.add("token", "限制名字的字符集", "normalizeDefinition", "letter := c", "第一个字符必须是小写英文字母。数字、下划线和连字符只能出现在它后面。", fmt.Sprintf("名称 %q", name))
	d.add("args", "保留分隔符和末尾空格", "execute", "return line[1:i]", "把名字和原始参数分别传给目录和处理器。输出中的转义符可以帮你验证空白是否被吞掉。", result)
}

func (d *example) cmdscopeExample(mode string) {
	base := map[string]string{"goal": "builtin.goal"}
	local := map[string]string{"goal": "custom"}
	token := "目标"
	if mode == "other" {
		local = nil
	}
	if mode == "rename" {
		base = map[string]string{"aim": "builtin.goal"}
		local = nil
	}
	if mode == "exact" {
		token = "goal"
	}
	d.Input = "/" + token
	name := learn.VisibleGoal(base, local, token)
	if name == "" {
		name = "无匹配"
	}
	d.add("global", "列出全局定义", "register", "range global", "保留全局目录给其他会话使用。每个会话只构造当前时刻可见的定义集合。", fmt.Sprint(base))
	d.add("scope", "只覆盖当前会话", "view", "range local", "同名的局部条目会遮住原版定义。切换到另一个会话，先前的全局条目仍然存在。", fmt.Sprintf("当前有 %d 个局部定义", len(local)))
	d.add("exact", "先试精确名字", "resolveCommand", "if _, ok := visible[token]", "键存在就按键选择，后续才查中文和英文别名。精确匹配成功仍要确认这个定义支持哪些入口。", token)
	d.add("identity", "按能力标识解析别名", "builtinCommandName", "id == \"builtin.goal\"", "位置和显示名字都可以变。别名只能找到仍然可见且带有内建身份的那个条目。", name)
}

func (d *example) queryrouteExample(mode string) {
	name, args := "compact", ""
	if mode == "extra" {
		args = " now"
	}
	if mode == "permission" {
		name = "permission"
	}
	if mode == "feedback" {
		name, args = "feedback", " price"
	}
	d.Input = "/" + name + args
	route := learn.CommandRoute(name, args)
	check := "没有进入命令附件校验"
	if route == "command" {
		check = "检查正文和图片数量"
	}
	d.add("shape", "先辨认参数形状", "queryCommand", "hasArgs :=", "空白尾巴会在 SDK 查询入口被裁掉。用参数是否实际存在来决定压缩和权限能否继续。", fmt.Sprintf("参数 %q", args))
	d.add("gate", "检查该入口开放的能力", "query", "switch builtin", "输入行以斜杠开始只能触发一次检查。即使反馈出现在目录里也不能成为 SDK 原生命令。", name)
	d.add("attachments", "只检查命中的命令", "queryCommandImages", "return \"command\"", "命令已经被选中才进入附件检查。格式错误应返回明确失败，不要再把相同内容投给模型。", check)
	d.add("route", "选择唯一的运行通道", "executeCompact", "case \"compact\"", "压缩带参数在 SDK 会走提示通道。直接调用原生压缩会给出用法错误，观察入口差异。", route)
}

func (d *example) cmdpairExample(mode string) {
	rows := []learn.CommandLog{{Kind: "run", ID: "a", Name: "goal"}, {Kind: "run", ID: "b", Name: "goal"}, {Kind: "done", ID: "b", Text: "second"}}
	if mode != "open" {
		rows = append(rows, learn.CommandLog{Kind: "done", ID: "a", Text: "first"})
	}
	id := "a"
	if mode == "early" {
		id = "b"
	}
	d.Input = "先发 a 再发 b · 取 " + id
	out, ok := learn.PairCommand(rows, id)
	if !ok {
		out = "仍在等 " + id
	}
	d.add("mint", "为本次运行分配唯一编号", "mintCommandId", "running := false", "同名命令可以同时在途。一次调用通过一个编号找到自己的两端，重开后也不能复用旧编号。", id)
	d.add("start", "先记录本次启动", "execute", "case \"run\":", "写启动事件让旁观者知道命令已经被接纳。附件失败时同一个编号还需要一条失败记录。", fmt.Sprintf("共有 %d 条事件", len(rows)))
	d.add("pair", "跳过其他调用的完成事件", "settleThrown", "if row.ID != want", "即使两个命令都叫 goal，也不能拿另一条的成功或失败替当前调用结算。", "先返回 "+rows[2].ID)
	d.add("done", "取自己的结算结果", "appendLifecycle", "return row.Text, true", "扫描结束时如果只有启动事件，保持未完成。这里配对不能由另一个回合的结束状态补齐。", out)
}

func (d *example) feedbackExample(mode string) {
	form := mode == "form" || mode == "category"
	note, category := "  ", ""
	if mode == "category" {
		category = "task-result"
	}
	if mode == "body" {
		note = "  price 42 "
	}
	d.Input = "命令"
	if form {
		d.Input = "表单"
	}
	d.Input += fmt.Sprintf(" · %q · %q", note, category)
	entry, ok := learn.FeedbackEntry(form, note, category)
	out := "用法错误"
	if ok {
		out = fmt.Sprintf("记录 %d 个字段", len(entry))
	}
	d.add("surface", "选择输入界面", "executeFeedbackCommand", "if !form", "命令要求至少一段非空正文。表单允许用户只选分类，也允许用户提交没有字段的反馈。", d.Input)
	d.add("live", "先确认将要写入的会话", "record", "entry := map", "实际表单服务还要先确认目标会话处于活跃状态。这里用一个固定的本地会话演示。", "本地练习会话")
	d.add("trim", "省略没有内容的字段", "recordFeedback", "if note !=", "裁掉首尾空白后再决定是否写 text。正文为空时依然可以保留一个经过验证的分类。", fmt.Sprintf("正文存在 %t · 分类存在 %t", entry["text"] != "", entry["category"] != ""))
	d.add("store", "核对最终事件", "recordInput", "return entry, true", "运行记录可以省略参数，反馈记录仍能包含正文。导出和提交之前要分别检查这两类事件。", out)
}

func (d *example) cmdreceiptExample(mode string) {
	host, failed, queued, idle := mode == "host", mode == "fail", mode == "wait" || mode == "done", mode == "done"
	d.Input = "/plan check"
	if host {
		d.Input = "/export"
	}
	if failed {
		d.Input = "/plan off + 图片"
	}
	state := learn.CommandStage(host, failed, queued, idle)
	d.add("receipt", "先区分宿主和 SDK", "REQUESTED", "if host", "网页导出命令先返回一份原生回执。此时没有 SDK 查询需要结算，下载动作也尚未发生。", fmt.Sprintf("宿主入口 %t", host))
	d.add("accept", "看命令是否产生输入", "accept", "if enqueued", "带消息的计划会产生新的输入。命令处理器可以先返回，但查询还要等属于自己的回合。", fmt.Sprintf("已排队 %t", queued))
	d.add("error", "确定是否已有失败结论", "check", "if failed", "若命令立即拒绝附件，等待空闲只会延迟错误通知。没有必要去等不相关的模型工作。", fmt.Sprintf("处理器失败 %t", failed))
	d.add("complete", "只在相应时机通知", "finish", "return \"completed\"", "普通命令、排队命令和宿主回执各有结束条件。由调用方决定是否还应等待一次额外通知。", state)
}
