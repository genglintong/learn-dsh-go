package main

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"

	"dsh-lesson/learn"
)

var editorScenarios = map[string]launchScenario{
	"acphello": {[]string{"text", "both", "absent", "unknown"}, [3]launchStep{
		{"读客户端的版本", "initialize", "answer := EditorReply{Version: 1}", "沿返回对象查看版本的来源，数一数会话能力的三个键。把客户端版本改大时哪个字段仍然恒定？"},
		{"先看存储和模型目录", "supportsAcpImagePrompts", "if !store || modalities == nil", "附件服务缺失、媒体类型不相交和目录查询失败都能走文本。逐个找出短路发生在哪里。"},
		{"只公告能接收的输入", "admitAcpPrompt", "answer.Image = slices.Contains", "沿提示词入口找到使用握手结果的地方。能力位影响下一次输入的接纳，声明了仍要复查具体路由。"},
	}},
	"acpdir": {[]string{"alias", "other", "moved", "missing"}, [3]launchStep{
		{"先验证入口", "validateWorkspaceParams", "if !filepath.IsAbs(saved)", "参数在创建和恢复前都要通过绝对路径检查。留意附加目录为空与真的要求第二个工作区的差别。"},
		{"寻找已保存的目录", "resumeSession", "a, okA := physical[saved]", "沿同一个会话标识找持久化头，追踪子代理、正在激活、目录不符各在哪一步返回。"},
		{"选择统一的比较方式", "sameDirectory", "return filepath.Clean(saved)", "一边失败时再读 catch 中比较的两个实参。两边都应取原路径进行词法比较。"},
	}},
	"acpkey": {[]string{"fresh", "spaces", "large", "empty"}, [3]launchStep{
		{"先读写入的两个字段", "encodeSessionListCursor", "raw, err := base64.RawURLEncoding", "原版写入时间和标识，顺序不可对调。观察字母表与末尾填充字符。"},
		{"拒绝不完整的位置", "decodeSessionListCursor", "if k.Created < 0", "数组长度、标识类型和安全整数三类条件分别防止什么错误？用不同语言对照数值范围。"},
		{"按同一规则重写", "canonical", "return k, k.Encode() == token", "把一份能成功解析的 JSON 改成多一个空格。查找原版再次编码的位置和对外统一的错误。"},
	}},
	"acppage": {[]string{"first", "next", "busy", "tail"}, [3]launchStep{
		{"筛掉无法恢复的记录", "filtered", "if r.Active || r.Child", "查出已打开、正在打开、插件内部持有的会话以及子代理各如何被排除，别让这些记录耗费页长。"},
		{"让同刻记录有稳定次序", "isAfterSessionListCursor", "return strings.Compare(a.ID, b.ID)", "对比原版时间比较和编号比较的方向，为什么相同时间不能全跳过？这里按 UTF-8 字节比较。"},
		{"确认多一条再返回游标", "nextCursor", "if len(out) == size", "在真正输出页尾编号之前确认后面还有合格记录，区分翻页的依据与下一页第一行。"},
	}},
	"acpblocks": {[]string{"mixed", "inline", "unsupported", "disabled"}, [3]launchStep{
		{"先判断所有类型", "admitAcpPrompt", "for _, b := range rows", "在写入附件以前先收集图片。注意最后一个块不合法时函数为何不能返回前面的文字。"},
		{"链接只生成文字", "resourceLinkText", "case \"resource_link\":", "核对名字和 URI 怎样转义、换行加在哪里，确认这里没有打开资源指向的文件。"},
		{"图片两侧保持顺序", "flushText", "out = append(out, b)", "遇到图片时先清空之前暂存的文字，遍历完成再冲刷一次。引用数组的索引只在图片分支递增。"},
	}},
	"acpchoice": {[]string{"newmodel", "invalid", "custom", "orphan"}, [3]launchStep{
		{"用二元值标识模型", "modelValue", "id, _ := json.Marshal", "观察模型编号与提供商被放进同一个数组。只比较模型名字会把哪两个选择混淆？"},
		{"保留仍在使用的选项", "state", "choices := append", "查找目录和当前值如何汇合。调用期间目录发生变化，也要能表示当前的选中状态。"},
		{"先确认选择再变更", "set", "return DeskModel{Provider:", "模型变更与档位变更各自依据哪组约束？跟到 resolveSelection，验证失败前不应提交新值。"},
	}},
	"acpmount": {[]string{"pair", "relative", "repeat", "legacy"}, [3]launchStep{
		{"分开计划与执行", "mountAcpMcpServers", "var out []DeskEndpoint", "观察原版在哪里完成整数组转换，又在哪里真正逐个挂载。这里先只产生计划。"},
		{"同一个会话内名字必须唯一", "resolveMcpConfigs", "if item.Name == \"\"", "查看名字规范化后的去重与绝对命令检查。工作目录来自会话，不取自调用进程的当前目录。"},
		{"明确 HTTP 的边界", "assertHttpUrl", "item.Dir = \"\"", "只允许绝对 HTTP 或 HTTPS 地址，转成内部 streamable-http 传输。旧传输和本地命令不能混用。"},
	}},
	"acpreply": {[]string{"allow", "unknown", "late", "cancel"}, [3]launchStep{
		{"先把工具卡片交给客户端", "drainUpdates", "call, ok := pending[request]", "原版等待已经排队的更新完成。对照工具调用编号和反向请求编号，解释各自关联的对象。"},
		{"接收端按请求取出等待者", "requestPermission", "delete(pending, request)", "检查配置里实际提供的两个选项。回包只有一次用途，思考按工具名匹配会把哪个请求唤醒。"},
		{"明确处理未识别的选择", "optionId", "if outcome == \"selected\"", "区分用户取消、选中允许一次和其余值。找出原版哪一条分支阻止默认放行。"},
	}},
	"acpfeed": {[]string{"normal", "failed", "thought", "other"}, [3]launchStep{
		{"按归属接收已提交事件", "onSessionEvent", "if e.Shop != shop", "先看事件从哪个会话进入，再看如何保护通知的输出顺序。复核事件和编辑器通知并非一一对应。"},
		{"按一条助手消息生成更新", "assistantUpdates", "if e.Usage", "思考和文本如何生成不同的块？即使模型本步只请求工具，也可能有独立的用量通知。"},
		{"同一个调用显示两次", "toolCallUpdate", "case \"tool/result\":", "沿 toolCallId 追踪标题、原始入参和最终状态。工具结果中的错误位决定卡片状态。"},
	}},
	"acpdrain": {[]string{"busy", "idle", "error"}, [3]launchStep{
		{"识别正在执行的请求", "close", "if activity != nil", "沿关闭路径查找正在接纳的请求和已经入队的请求。后续步骤依赖哪一种状态？"},
		{"把停止信号送达执行方", "cancelPrompt", "activity.Cancel()", "观察取消如何传到接纳控制器和 Agent。已发出取消不表示后续工作已经都完成。"},
		{"等待归还写入权", "settleAfterQuiescence", "activity.Wait()", "检查空闲状态、事件序号、子树工作和输出队列。原版如何发现等待期间又发生的变化？"},
	}},
}

func editorObservations(sample, mode string) (input, middle, result string) {
	switch sample {
	case "acphello":
		store := mode != "absent"
		modalities := []string{"text", "image"}
		if mode == "text" {
			modalities = modalities[:1]
		}
		if mode == "unknown" {
			modalities = nil
		}
		input = "客户端请求 v99"
		middle = fmt.Sprintf("附件就绪 %t · 模型输入 %v", store, modalities)
		got := learn.EditorHello(99, store, modalities)
		result = fmt.Sprintf("协商 v%d · 图片 %t", got.Version, got.Image)

	case "acpdir":
		demoRoot, _ := filepath.Abs(".")
		a := filepath.Join(demoRoot, "shop")
		b := filepath.Join(demoRoot, "alias")
		links := map[string]string{a: a, b: a}
		switch mode {
		case "other":
			links[b] = b
		case "moved":
			delete(links, a)
		case "missing":
			links = nil
			b = a + string(filepath.Separator) + "."
		}
		input = "记录 shop · 申请 " + filepath.Base(b)
		middle = fmt.Sprintf("可解析的路径 %d 条", len(links))
		result = fmt.Sprintf("同一工作区 %t", learn.MatchCounter(a, b, links))

	case "acpkey":
		raw := `[20,"b"]`
		switch mode {
		case "spaces":
			raw = `[20, "b"]`
		case "large":
			raw = `[9007199254740992,"b"]`
		case "empty":
			raw = `[20,""]`
		}
		input = "位置 " + raw
		token := base64.RawURLEncoding.EncodeToString([]byte(raw))
		middle = "客户端交回 " + token
		k, valid := learn.ReadDeskKey(token)
		result = "拒绝游标"
		if valid {
			result = fmt.Sprintf("从 %d / %s 继续", k.Created, k.ID)
		}

	case "acppage":
		rows := []learn.CounterRow{{Created: 20, ID: "c"}, {Created: 20, ID: "a"}, {Created: 20, ID: "b", Active: mode == "busy"}, {Created: 19, ID: "d"}, {Created: 22, ID: "worker", Child: true}}
		var after *learn.CounterRow
		if mode == "next" {
			after = &rows[2]
			rows = append(rows, learn.CounterRow{Created: 30, ID: "new"})
		}
		if mode == "tail" {
			rows = []learn.CounterRow{rows[0], rows[3]}
		}
		input = fmt.Sprintf("存档 %d 条 · 页长 2", len(rows))
		middle = "从头筛选，隐藏活动项和子代理"
		if after != nil {
			middle = "插入 new，仍从 (20,b) 之后继续"
		}
		ids, key := learn.DeskPage(rows, after, 2)
		result = fmt.Sprintf("展示 %v · ", ids)
		if key == nil {
			result += "到底"
		} else {
			result += "续读 " + key.ID
		}

	case "acpblocks":
		rows := []learn.DeskPart{{Kind: "text", Value: "读"}, {Kind: "resource_link", Name: "价签", Value: "file:///label"}}
		if mode != "inline" {
			rows = append(rows, learn.DeskPart{Kind: "image", Value: "label"}, learn.DeskPart{Kind: "text", Value: "多少钱"})
		}
		if mode == "unsupported" {
			rows = append(rows, learn.DeskPart{Kind: "audio"})
		}
		input = fmt.Sprintf("编辑器提供 %d 块", len(rows))
		middle = fmt.Sprintf("允许图片 %t · 链接只转文字", mode != "disabled")
		out, ok := learn.JoinDeskInput(rows, mode != "disabled")
		result = "整批拒绝"
		if ok {
			result = "顺序"
			for _, v := range out {
				result += " " + v.Kind
			}
		}

	case "acpchoice":
		old := learn.DeskModel{Provider: "api", Model: "flash", Effort: "low"}
		value := `["api","pro"]`
		if mode == "invalid" {
			value = `["account","pro"]`
		}
		if mode == "orphan" {
			value = `["api","flash"]`
		}
		input = "当前 api/flash · low，目录只列 pro"
		middle = "提交 " + value
		next, ok := learn.PickDeskModel(old, []string{"pro"}, value)
		if !ok {
			result = next.Model + " · 保留 " + next.Effort
		} else if mode == "custom" {
			next.Effort = "off"
			result = next.Model + " · 指定 " + next.Effort
			middle += " 再指定 off"
		} else {
			result = next.Model + " · 默认档位"
		}

	case "acpmount":
		cwd, _ := filepath.Abs(".")
		a := learn.DeskEndpoint{Name: "stock", Kind: "stdio", Target: filepath.Join(cwd, "lookup")}
		b := learn.DeskEndpoint{Name: "prices", Kind: "http", Target: "https://example.invalid/mcp"}
		switch mode {
		case "relative":
			a.Target = "lookup"
		case "repeat":
			b.Name = a.Name
		case "legacy":
			b.Kind = "sse"
		}
		input = "本地 " + a.Name + " · 另一项 " + b.Name
		middle = fmt.Sprintf("绝对路径 %t · 传输 %s", filepath.IsAbs(a.Target), b.Kind)
		out, ok := learn.DeskMounts(cwd, []learn.DeskEndpoint{a, b})
		result = "拒绝整张清单"
		if ok {
			result = fmt.Sprintf("可以挂载 %d 项", len(out))
		}

	case "acpreply":
		p := map[string]string{"r1": "save", "r2": "edit"}
		out, choice := "selected", "allow-once"
		switch mode {
		case "cancel":
			out = "cancelled"
		case "unknown":
			choice = "always"
		case "late":
			learn.AnswerOnce(p, "r1", out, choice)
		}
		input = "r1→save · r2→edit"
		call, answer := learn.AnswerOnce(p, "r1", out, choice)
		middle = fmt.Sprintf("收到 r1 %s · 还在等待 %d 项", choice, len(p))
		result = "无等待者"
		if call != "" {
			result = call + " · " + answer
		}

	case "acpfeed":
		owner := "shop"
		if mode == "other" {
			owner = "branch"
		}
		first := learn.DeskEvent{Shop: owner, Kind: "assistant/message", Usage: true}
		if mode == "thought" {
			first.Blocks = []string{"reasoning"}
		}
		events := []learn.DeskEvent{first, {Shop: owner, Kind: "tool/call"}, {Shop: owner, Kind: "tool/result", Failed: mode == "failed"}, {Shop: "shop", Kind: "assistant/message", Usage: true, Blocks: []string{"text"}}}
		input = "当前 shop · 工具归属 " + owner
		middle = fmt.Sprintf("输入 %d 个事件，按消息追加用量", len(events))
		result = strings.Join(learn.DeskUpdates("shop", events), " → ")

	case "acpdrain":
		var order []string
		a := &learn.DeskActivity{Cancel: func() { order = append(order, "取消") }, Wait: func() { order = append(order, "等待收尾") }}
		if mode == "idle" {
			a = nil
		}
		input = fmt.Sprintf("关闭时有任务 %t", a != nil)
		middle = "停止信号和写入完成分开确认"
		_ = learn.ReleaseDesk(a, func() error {
			if mode == "error" {
				order = append(order, "释放失败")
				return fmt.Errorf("flush")
			}
			order = append(order, "释放")
			return nil
		})
		result = strings.Join(order, " → ")
	}
	return
}
