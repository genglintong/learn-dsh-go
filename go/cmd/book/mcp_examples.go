package main

import (
	"dsh-lesson/learn"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

func (d *example) mcpExample(mode string) error {
	modes := map[string][]string{
		"rpcpair":   {"reverse", "notice", "duplicate", "late"},
		"mcpcursor": {"two", "repeat", "broken", "cap", "changed"},
		"toolname":  {"dot", "under", "plain", "long"},
		"mcpload":   {"valid", "mixed", "twice", "old", "empty"},
		"blobview":  {"blob", "nested", "plain", "other"},
		"mcpschema": {"wrong", "valid", "missing", "business", "rpc", "free"},
		"mcpstream": {"split", "notice", "other", "eof"},
		"reconnect": {"expired", "lost", "resource", "gone", "again", "cancel"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown mcp mode")
	}
	switch d.Sample {
	case "rpcpair":
		d.rpcpairExample(mode)
	case "mcpcursor":
		d.mcpcursorExample(mode)
	case "toolname":
		d.toolnameExample(mode)
	case "mcpload":
		d.mcploadExample(mode)
	case "blobview":
		d.blobviewExample(mode)
	case "mcpschema":
		d.mcpschemaExample(mode)
	case "mcpstream":
		d.mcpstreamExample(mode)
	case "reconnect":
		d.reconnectExample(mode)
	}
	return nil
}
func (d *example) rpcpairExample(mode string) {
	incoming := []learn.RPCReply{{ID: 42, Text: "ruler"}, {ID: 41, Text: "pencil"}}
	switch mode {
	case "notice":
		incoming = slices.Insert(incoming, 1, learn.RPCReply{Text: "changed"})
	case "duplicate":
		incoming = slices.Insert(incoming, 1, learn.RPCReply{ID: 42, Text: "again"})
	case "late":
		incoming[1].ID = 40
	}
	d.Input = fmt.Sprintf("等待 41 和 42 · 收到 %v", incoming)
	d.add("bind", "请求先登记", "connect", "slots[id] = index", "先给两个请求各留一个位置。编号由请求方产生，服务可以任意选择响应顺序。", "41 → 位置 0 · 42 → 位置 1")
	d.add("route", "先来的由谁接收", "run", "index, waiting := slots[reply.ID]", "第一份回复属于尺子。查到编号四十二后，只能填写第二个位置，不会替铅笔结算。", "位置 1 得到 ruler")
	remaining := "等待 41"
	if mode == "duplicate" {
		remaining = "重复的 42 已忽略"
	} else if mode == "notice" {
		remaining = "通知没有登记位置"
	} else if mode == "late" {
		remaining = "编号 40 已经失效"
	}
	d.add("retire", "删掉已结算的编号", "run", "delete(slots, reply.ID)", "删除等待项后，重复消息和迟到消息都找不到收件人。通知另走目录更新通道。", remaining)
	ordered := learn.MatchReplies([]int{41, 42}, incoming)
	values := []string{"等待", "等待"}
	for i, r := range ordered {
		if r.ID > 0 {
			values[i] = r.Text
		}
	}
	d.add("join", "按请求顺序检查", "connect", "return ordered", "查看两个位置各自的结果。没有收到合法回复的位置保留为空，由外层期限处理。", strings.Join(values, " · "))
}

func (d *example) mcpcursorExample(mode string) {
	pages := []learn.MCPPage{{Next: "p2", Items: []string{"pencil"}}, {Cursor: "p2", Items: []string{"terms"}}}
	switch mode {
	case "broken":
		pages[1].Failed = true
	case "repeat":
		pages[1].Next = "p2"
		pages[1].Items = []string{"pencil"}
	case "changed":
		pages = slices.Insert(pages, 1, learn.MCPPage{Cursor: "p2", Next: "p2", Items: []string{"ruler"}})
	case "cap":
		pages = nil
		cursor := ""
		for i := 1; i <= 65; i++ {
			next := fmt.Sprint(i)
			pages = append(pages, learn.MCPPage{Cursor: cursor, Next: next, Items: []string{"pencil"}})
			cursor = next
		}
	}
	d.Input = fmt.Sprintf("resources/list · 输入 %d 页", len(pages))
	d.add("start", "先记下续页位置", "listResources", "cursor := start", "第一次不提供游标。服务器返回铅笔和下一页的位置，此时结果只放在局部变量里。", "收集 pencil · 还有下一页")
	d.add("check", "第二页是否可信", "listResources", "i >= 64 || page.Failed || page.Cursor != cursor", "每页都核对请求位置与错误。游标是服务器给的字符串，不要把它当数字自己加一。", fmt.Sprintf("游标 %s · 失败 %t", pages[1].Cursor, pages[1].Failed))
	mark := "没有重复"
	if mode == "repeat" {
		mark = "重复同一页，保留一份"
	} else if mode == "changed" {
		mark = "游标相同，新增 ruler"
	} else if mode == "broken" {
		mark = "失败后不再比较"
	} else if mode == "cap" {
		mark = "一直有续页，到达上限"
	}
	d.add("repeat", "为何不能只比较游标", "list_mcp_resources", "slices.Equal(page.Items, previous)", "游标没有移动却带回新项目时还要继续收集。只有内容也和前页一样才停止追加。", mark)
	all, ok := learn.GatherPages("", pages)
	result := strings.Join(all, " · ")
	if !ok {
		result = "拒绝部分目录"
	}
	d.add("publish", "决定能否交付目录", "listResources", "return all, true", "成功走完才把收集结果交给模型。若第二页失败或取页次数超限，返回一项可诊断的错误。", result)
}

func (d *example) toolnameExample(mode string) {
	raw := map[string]string{"dot": "label.price", "under": "label_price", "plain": "lookup", "long": strings.Repeat("pencil", 12)}[mode]
	d.Input = "shop · " + raw
	joined := "mcp__shop__" + raw
	d.add("join", "先分服务", "publicToolName", "joined :=", "两个服务器都可能提供 lookup。把服务器名放进公开名称，仍保留原名用于真正发包。", joined)
	safe := strings.ReplaceAll(joined, ".", "_")
	d.add("filter", "点号与下划线", "publicToolName", "safe := badToolChar", "点号换成下划线后，两个原名可能映射成同一个字符串。比较改写前后的值来发现碰撞风险。", fmt.Sprintf("改写 %t · 长度 %d", joined != safe, len(safe)))
	stable := joined == safe && len(safe) <= 64
	branch := "取前 51 位，添加 12 位后缀"
	if stable {
		branch = "保留完整公开名称"
	}
	d.add("limit", "预算分给前缀和后缀", "publicToolName", "joined == safe && len(safe) <= 64", "直接可用的名字原样保留。否则先给分隔符和后缀留十三位，摘要使用未替换的原名。", branch)
	out := learn.ExposedName("shop", raw)
	if mode == "long" {
		out = fmt.Sprintf("长度 %d", len(out))
	}
	d.add("result", "模型看到的定义", "syncTools", "return prefix +", "对照带点和带下划线的两个名字。远端都仍按自己的原名接收请求，无需从公开名猜回去。", out)
}
func (d *example) mcploadExample(mode string) {
	names := []string{"lookup"}
	switch mode {
	case "mixed":
		names = append(names, "missing")
	case "twice":
		names = append(names, "lookup")
	case "empty":
		names = nil
	}
	loaded := map[string]bool{"lookup": mode == "old"}
	d.Input = fmt.Sprintf("本次请求 %v · 之前可用 %t", names, loaded["lookup"])
	before := loaded["lookup"]
	d.add("snapshot", "冻结本步清单", "load", "if len(names) == 0", "模型已经按本步可见清单规划了整批调用。保留这个快照，后续加载不会改变它。", fmt.Sprintf("本步 lookup 可用 %t", before))
	added, present, valid := learn.LoadSelection(map[string]bool{"lookup": true}, loaded, names)
	d.add("check", "逐个核对原名", "load", "if !offered[name]", "先查服务提供的原始名称，任何一个未知名都会使整组申请失败，连先出现的合法项也不登记。", fmt.Sprintf("整组有效 %t", valid))
	d.add("publish", "分清重复和已有", "load", "if loaded[name]", "同一批重复写两次只办理一次，另一次请求里已经登记过的名字才属于已有项目。", fmt.Sprintf("新增 %v · 原有 %v", added, present))
	visible := func(b bool) string {
		if b {
			return "可用"
		}
		return "隐藏"
	}
	d.add("next", "重建下一步清单", "publish", "return added, present, true", "下一次模型请求才重新询问当前 Agent 的工具目录，其他 Agent 的清单保持独立。", "本步"+visible(before)+" · 下步"+visible(loaded["lookup"]))
}
func (d *example) blobviewExample(mode string) {
	item := map[string]any{"text": "价格 7"}
	switch mode {
	case "blob":
		item["blob"] = "AAECAw=="
	case "nested":
		item["extra"] = map[string]any{"blob": "AAECAw=="}
	case "other":
		item["label"] = "AAECAw=="
	}
	input := map[string]any{"contents": []any{item}}
	d.Input = "shop · 铅笔资源 · " + map[string]string{"plain": "只有正文", "blob": "正文和二进制", "nested": "二进制在扩展字段", "other": "相同值用作标签"}[mode]
	d.add("boundary", "先确定读者", "read_mcp_resource", "out := make(map[string]any, len(v))", "远端返回的数据还可以供程序处理。另建一棵用于模型的树，避免覆盖原始对象。", "原对象与展示副本分开")
	d.add("walk", "遍历数组里的对象", "renderResourceResult", "rows[i] = ResourceView(item)", "一个资源可以有不同媒体类型的多个内容块。每层都要向下走，扩展字段也可能再嵌一层对象。", fmt.Sprintf("第一项有 %d 个字段", len(item)))
	view := learn.ResourceView(input)
	output, _ := json.Marshal(view)
	d.add("field", "只处理键名和类型都匹配的值", "renderResourceResult", `key == "blob"`, "判断字段名和类型，不根据字面长相猜测二进制。普通标签即使恰好长得一样也应保留。", fmt.Sprintf("生成长度提示 %t", strings.Contains(string(output), "base64 characters")))
	final := "价格可见 · 二进制隐藏"
	if strings.Contains(string(output), "AAECAw==") {
		final = "保留普通字符串"
	} else if !strings.Contains(string(output), "base64 characters") {
		final = "价格可见 · 仅文本"
	}
	d.add("deliver", "模型能看见什么", "renderResourceResult", "out[key] = ResourceView(item)", "展开模型端的副本，核对价格还在。原始二进制大小通过摘要报告，业务代码仍可读到原值。", final)
}

func (d *example) mcpschemaExample(mode string) {
	r := learn.Receipt{HasSchema: true, Text: "amount=7", Data: map[string]any{"total": "7"}}
	switch mode {
	case "valid":
		r.Data["total"] = float64(7)
	case "free":
		r.HasSchema = false
	case "missing":
		r.Data = nil
	case "rpc":
		r.RequestFailed = true
	case "business":
		r.BusinessError = true
	}
	d.Input = fmt.Sprintf("可读文本 amount=7 · total 为 %T", r.Data["total"])
	d.add("rpc", "先看请求是否完成", "mcpRequestError", "if r.RequestFailed", "请求被拒绝或连接断开时，调用方没有得到业务层成功响应，不能因为示例文本好看就继续。", fmt.Sprintf("请求失败 %t", r.RequestFailed))
	d.add("business", "检查远端业务判断", "createExecutor", "if r.BusinessError", "服务有权拒绝数量为零的订单。此时直接保留业务失败原因，跳过只针对成功回执的约束。", fmt.Sprintf("业务拒绝 %t", r.BusinessError))
	d.add("schema", "声明了哪种输出", "compileOutputCheck", "if !r.HasSchema", "只有成功的远端调用才走到这里。工具声明要求整数时，显示为同一个七也可能有两种类型。", fmt.Sprintf("声明输出约束 %t", r.HasSchema))
	d.add("data", "使用结构化字段完成判定", "compileOutputCheck", "math.Trunc(total) != total", "检查字段是否存在、解码类型和整数条件。切换输入时观察哪个错误先得到报告。", learn.CheckReceipt(r))
}

func (d *example) mcpstreamExample(mode string) {
	id := 3
	prefix := ": heartbeat\r\n\r\n"
	if mode == "other" {
		id = 4
	}
	if mode == "notice" {
		prefix += "data: {\"method\":\"notifications/tools/list_changed\"}\n\n"
	}
	end := "\r\n\r\n"
	if mode == "eof" {
		end = "\r\n"
	}
	first := prefix + "da"
	second := fmt.Sprintf("ta: {\"id\":%d,\r\ndata: \"result\":{\"text\":\"price=7\"}}%s", id, end)
	d.Input = fmt.Sprintf("等待 3 · 回复编号 %d · 有空行 %t", id, mode != "eof")
	d.add("chunks", "先把网络块还原成行", "createTransport", "scanner := bufio.NewScanner(input)", "第一批字节停在单词 data 的中间。让按行读取器先等到换行，不能对每一批网络字节分别解码。", "da ＋ ta 还原成 data")
	d.add("fields", "保留所有数据行", "StreamableHTTPClientTransport", "parts = append(parts,", "跳过心跳注释。保留同一事件的所有数据行，行间补换行，才能还原完整的 JSON 对象。", "两条数据行")
	d.add("flush", "遇到空行再结算", "StreamableHTTPClientTransport", `line != "" || len(parts) == 0`, "空行结束一条事件。截断连接时，即使缓冲区里的字节能组成 JSON，也不代替远端发出结束边界。", fmt.Sprintf("允许提交 %t", mode != "eof"))
	out, ok := learn.ReadEvent(io.MultiReader(strings.NewReader(first), strings.NewReader(second)), 3)
	if !ok {
		out = "未结算"
	}
	d.add("match", "把完整消息送回等待者", "run", "msg.ID == want", "完整消息还可能是目录通知或另一个请求的响应。最后一步沿用前面登记的请求编号核对归属。", out)
}
func (d *example) reconnectExample(mode string) {
	refused, resource, repeated, available, canceled := mode != "lost", mode == "resource", mode == "again", mode != "gone", mode == "cancel"
	d.Input = map[string]string{"expired": "旧会话被明确拒绝", "resource": "资源读取被拒绝", "lost": "服务不可用", "gone": "新目录没有原工具", "again": "已经发过第二次", "cancel": "等待期间调用者离开"}[mode]
	d.add("classify", "能否确定远端没有执行", "sessionRejected", "!refused || resource || alreadyRetried", "执行结果未知时，远端可能已经接受了有副作用的操作。只有能确定会话被拒绝时才考虑继续。", fmt.Sprintf("明确拒绝 %t", refused))
	d.add("scope", "限制请求种类与次数", "refusal", "if !refused", "自动重发只适用于工具执行，资源读取交给调用方决定何时再试。一次补发后也必须停止。", fmt.Sprintf("资源 %t · 已补发 %t", resource, repeated))
	d.add("live", "等待期间也要尊重取消", "sendAgain", "if canceled", "恢复连接有自己的等待预算。如果使用者撤销了原来的请求，就算恢复成功也不能替他继续执行。", fmt.Sprintf("撤销 %t · 新目录仍有工具 %t", canceled, available))
	result := "停止"
	if learn.RetryDecision(refused, resource, repeated, available, canceled) {
		result = "补发一次"
	}
	d.add("retry", "只查询紧邻的新目录", "sendAgain", "return nextOffersTool", "重连后重新用远端原名查找处理函数。若该工具已经撤下，旧函数不能再替新连接工作。", result)
}
