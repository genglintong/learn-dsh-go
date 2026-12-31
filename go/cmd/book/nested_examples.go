package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) nestedExample(mode string) error {
	modes := map[string][]string{
		"depth":      {"host", "two", "zero", "managed"},
		"agentpath":  {"left", "right", "direct", "more"},
		"treeslot":   {"full", "busy", "cold", "released"},
		"preorder":   {"order", "missing", "cycle", "orphan"},
		"stopbranch": {"desc", "prefix", "lead", "self"},
		"forkowner":  {"two", "first", "resume", "twice", "nested"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown nested mode")
	}
	switch d.Sample {
	case "depth":
		d.depthExample(mode)
	case "agentpath":
		d.agentpathExample(mode)
	case "treeslot":
		d.treeslotExample(mode)
	case "preorder":
		d.preorderExample(mode)
	case "stopbranch":
		d.stopbranchExample(mode)
	case "forkowner":
		d.forkownerExample(mode)
	}
	return nil
}

func (d *example) depthExample(mode string) {
	one, two, zero, managed := 1, 2, 0, -1
	var shared, tool *int
	setting := "未设置，默认一层"
	switch mode {
	case "two":
		shared = &two
		setting = "共享两层"
	case "zero":
		shared = &two
		tool = &zero
		setting = "共享两层 · 工具零层"
	case "managed":
		shared = &one
		tool = &managed
		setting = "共享一层 · 提供方管理"
	}
	d.Input = "price 已经在第 1 层 · " + setting
	d.add("current", "别把重开的子任务当根", "delegationDepthOf", "next := current + 1", "报价助手已经从根接过一次任务。即使它是刚从文件重开的，也要从原来的第一层继续算。", "1 → 2")
	d.add("budget", "从调用工具找限制", "resolveMaxDepth", "if tool != nil", "工具设置优先，零表示禁止新增委派。只有没有配置时才退到共享值和缺省值。", setting)
	next, allowed := learn.NextDepth(1, shared, tool)
	verb := "拒绝"
	if allowed {
		verb = "允许"
		if mode == "managed" {
			verb = "宿主放行"
		}
	}
	d.add("admit", "比较孩子所在的层数", "resolveChildDepth", "limit < 0 || next <= limit", "边界处允许孩子刚好到达上限。再下一层的请求会被拒绝，不会给失败的名字写入目录。", fmt.Sprintf("%s第 %d 层", verb, next))
}

func (d *example) agentpathExample(mode string) {
	parent := map[string]string{"left": "price", "right": "tax", "direct": "lead", "more": "price/math"}[mode]
	name := "math"
	if mode == "more" {
		name = "more"
	}
	d.Input = fmt.Sprintf("发起者 %s · 请求名字 %s", parent, name)
	d.add("reserve", "先在自己的目录占名", "SiblingNameReservations", "func NameBranch(", "同一个父任务里的两个同名请求需要排队判重。换到另一个父任务时，可以再次使用同一个本地名。", name)
	d.add("append", "根不计入路径前缀", "joinAgentPath", `parent == "lead"`, "如果直接写成 lead 加斜线，根孩子的地址就变了。非根父级则必须保留沿途的每个名字。", parent)
	path := learn.NameBranch(parent, name)
	d.add("find", "沿每一段找回成员", "resolveAgentPath", `parent + "/" + name`, "模型收到完整名称。原版逐个查阅父目录，课程把查好的路径放进内存索引。两边都不把它当作文件路径。", path)
}

func (d *example) treeslotExample(mode string) {
	active := map[string]bool{"price": mode != "released", "price/math": true, "tax": false}
	target := map[string]string{"full": "stock", "busy": "price/math", "cold": "tax", "released": "tax"}[mode]
	d.Input = fmt.Sprintf("共享 2 个名额 · price 在线 %t · price/math 在线 · 请求 %s", active["price"], target)
	d.add("resident", "先查目标有没有正在运行", "deliverToMember", "if live[target]", "同一个成员正在回答问题时，新的消息可以送进原收件箱。只有创建和重开才会启动另一份执行。", fmt.Sprintf("已在线 %t", active[target]))
	count := 0
	for _, on := range active {
		if on {
			count++
		}
	}
	d.add("root", "从根看两层占用", "materialize", "for _, active := range live", "目录有三条记录，只有两条可能正在占用名额。把父级和孩子放在两个独立计数器里会多放行。", fmt.Sprintf("占用 %d / 2", count))
	choice := "拒绝激活"
	if learn.CanActivate(active, target, 2) {
		choice = "允许新激活"
		if active[target] {
			choice = "投递到原执行"
		}
	}
	d.add("slot", "只为新执行扣名额", "ActivationPool", "return used < limit", "到达上限时不再新开执行。使用已占名额的收信路径，仍然能够给忙碌的成员送去纠正信息。", choice)
}

func (d *example) preorderExample(mode string) {
	edges := map[string][]string{"R": {"P", "T"}, "P": {"M", "N"}, "T": {"X"}}
	switch mode {
	case "missing":
		delete(edges, "P")
	case "cycle":
		edges["M"] = []string{"P", "R"}
		edges["T"] = []string{"M", "X"}
	case "orphan":
		delete(edges, "P")
		delete(edges, "T")
		edges["Z"] = []string{"X"}
	}
	d.Input = fmt.Sprintf("根 R · P 的目录 %v · T 的目录 %v · 场景 %s", edges["P"], edges["T"], map[string]string{"order": "普通登记", "missing": "P 不可用", "cycle": "M 指回 P 和 R", "orphan": "X 只属于孤立的 Z"}[mode])
	d.add("top", "先读一个父目录", "listChildren", "list := children[id]", "根只记录 P 和 T，孙子由自己的父级记录。查找从这个根开始，不能顺手把旁边所有文件都算进来。", "P 在 T 之前")
	d.add("stack", "倒着入栈再从末尾取", "listDescendants", "stack = append(stack, list[i])", "先压 T 再压 P。取出 P 后立即放入它的孩子，沿着这条分支读完，再回头处理 T。", "栈底 T · 栈顶 P")
	d.add("visited", "同一个编号只展开一次", "listDescendants", "if id == \"\" || seen[id]", "再次见到同一编号直接跳过。遇到失联成员仍保留已有位置，真实工具还会显示它的诊断原因。", strings.Join(learn.CatalogWalk("R", edges), " "))
}

func (d *example) stopbranchExample(mode string) {
	caller, target := "price", "price/math"
	if mode == "lead" {
		caller = "lead"
	} else if mode == "prefix" {
		target = "price2/math"
	} else if mode == "self" {
		target = "price"
	}
	d.Input = caller + " 请求停止 " + target
	d.add("resolve", "分清父子和同名开头", "parentAgentPath", "func MayStop(", "路径从目录中解析得到，不能由来信者自报身份。先拿到发起者和目标，再逐段判断从属关系。", caller+" → "+target)
	d.add("self", "自己不能停止自己", "interrupt", "caller == target", "中断只针对其他成员。既不能拿自己当目标，也不能通过子任务控制工具反过来叫停根。", fmt.Sprintf("相同身份 %t", caller == target))
	result := "拒绝中断"
	if learn.MayStop(caller, target) {
		result = "允许发出中断"
	}
	d.add("cancel", "前缀必须停在段边界", "interrupt", `strings.HasPrefix(target, caller+"/")`, "price2 的前五个字符也能匹配 price。补上分隔符再比较，才能把旁支排除。获准发信号后仍要等待任务真正退出。", result)
}

func (d *example) forkownerExample(mode string) {
	rows := []string{"descriptor", "end", "inherit", "descriptor"}
	switch mode {
	case "first":
		rows = rows[:1]
	case "resume":
		rows[2] = "resume"
	case "twice":
		rows = append(rows, "descriptor")
	case "nested":
		rows = append(rows, "end", "inherit", "descriptor")
	}
	d.Input = strings.Join(rows, " → ")
	d.add("cut", "只继承闭合的回合", "completedTurnPrefix", `rows[i-2] != "end"`, "先在父日志里找已经结束的回合。第一轮就分叉时没有这样的历史，孩子可以直接写自己的身份。", fmt.Sprintf("共 %d 行", len(rows)))
	d.add("seed", "区分继承和普通重开", "restoreTarget", `rows[i-1] != "inherit"`, "两种边界在磁盘上都叫同一个事件名，只有带继承标记的那一行可以分开父级历史和子级运行。", strings.Join(rows, " · "))
	i := learn.BranchIdentity(rows)
	out := "拒绝接管"
	if i >= 0 {
		out = fmt.Sprintf("身份在第 %d 行", i+1)
	}
	d.add("owner", "只用本段身份接管", "foldSubagentDescriptor", "owner = i", "示例按人习惯从一数行，函数返回从零开始的下标。旧身份只解释来历，本段重复身份则触发课程的保护检查。", out)
}
