package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) authorizationExample(mode string) error {
	modes := map[string][]string{
		"slotname":   {"normal", "ref", "extra"},
		"wirevalue":  {"trim", "inner", "nothing", "wide"},
		"payorder":   {"auto", "account", "key", "filter"},
		"targetsite": {"port", "alternate", "named"},
		"authpick":   {"absent", "broken", "ready", "none"},
		"recordcopy": {"copy", "add", "remove"},
		"flowowner":  {"first", "unknown", "busy", "missing"},
		"authcommit": {"start", "stop", "old", "inflight"},
		"authproof":  {"ok", "previous", "deleted", "cancel"},
		"shellnames": {"plain", "named", "lower"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown authorization mode")
	}
	switch d.Sample {
	case "slotname":
		d.slotnameExample(mode)
	case "wirevalue":
		d.wirevalueExample(mode)
	case "payorder":
		d.payorderExample(mode)
	case "targetsite":
		d.targetsiteExample(mode)
	case "authpick":
		d.authpickExample(mode)
	case "recordcopy":
		d.recordcopyExample(mode)
	case "flowowner":
		d.flowownerExample(mode)
	case "authcommit":
		d.authcommitExample(mode)
	case "authproof":
		d.authproofExample(mode)
	case "shellnames":
		d.shellnamesExample(mode)
	}
	return nil
}

func (d *example) slotnameExample(mode string) {
	name := map[string]string{"normal": "shop/price", "ref": "BASKET_PRICE", "extra": "shop/price/item"}[mode]
	d.Input = "待检查的名字 " + name
	parts := strings.Split(name, "/")
	result := "拒绝记录键"
	if learn.PairName(name) {
		result = "可登记"
	}
	d.add("ref", "两个名字用途不同", "REF_PATTERN", "func PairName", "先判断调用者要找的是环境变量还是一条授权记录。两者的分隔方式和大小写约定不同。", name)
	d.add("pair", "从外部输入拆分", "parseCredentialKey", "len(parts) != 2", "多写一段也要拒绝。只取开头两段会把不同的记录名字错误地合并到一起。", fmt.Sprintf("共 %d 段", len(parts)))
	d.add("name", "逐段检查再登记", "credentialKey", "part[0] < 'a'", "两侧的第一位都只能是小写字母，后面的字符可以再用数字和连字符。", result)
}

func (d *example) wirevalueExample(mode string) {
	sample := map[string]string{"trim": "  price  ", "inner": "p rice", "nothing": "  ", "wide": "价格"}[mode]
	d.Input = "合成样本 " + mode
	ok := learn.HeaderReady(sample)
	result := "拒绝"
	if ok {
		result = "允许"
	}
	d.add("obtain", "值来自宿主", "resolveCredentialRef", "func HeaderReady", "配置只保存引用名。练习用内置字符串模拟查询后的结果，观察步骤只报告长度。", fmt.Sprintf("原始长度 %d 字节", len(sample)))
	d.add("trim", "去外围空白", "normalizeApiKey", "body == \"\"", "先去掉首尾空白。这样请求层只处理规范化后的值，纯空白仍然要失败。", fmt.Sprintf("余下 %d 字节", len(strings.TrimSpace(sample))))
	d.add("ascii", "检查内部字符", "resolveAuth", "r < '!'", "内部空格、控制字符和非 ASCII 字符都不能用。在拼接请求前就交出明确结论。", result)
}

func (d *example) payorderExample(mode string) {
	route := map[string]string{"auto": "", "account": "account", "key": "api-key", "filter": "api-key"}[mode]
	accepts := []string{"api-key", "account"}
	if mode == "filter" {
		accepts = accepts[1:]
	}
	d.Input = "自动选择，接受 " + strings.Join(accepts, "、")
	order := learn.AuthOrder("auto", route, accepts)
	choice := strings.Join(order, " → ")
	if choice == "" {
		choice = "无候选"
	}
	label := route
	if label == "" {
		label = "未匹配"
	}
	d.add("lookup", "先查部署类型", "connect", "func AuthOrder", "路由名决定偏好，不需要读取凭据。每种授权方式都有自己的部署和配置。", label)
	d.add("order", "自动模式下排序", "order", "route == \"account\"", "账号路线允许密钥候补，密钥路线只有自己。无法匹配路由时才使用通用顺序。", fmt.Sprintf("账号优先 %t", route == "account"))
	d.add("accepted", "按调用方能力过滤", "candidates", "slices.Contains", "调用方只接受账号时，密钥专用路线会变成空列表。不能在过滤后重新补候选项。", choice)
}

func (d *example) targetsiteExample(mode string) {
	a := learn.DeploymentSite{Scheme: "https", Host: "shop"}
	b := a
	b.Port = 443
	if mode == "alternate" {
		b.Port = 8443
	}
	b.UserInfo = mode == "named"
	d.Input = fmt.Sprintf("服务 shop，目标端口 %d", b.Port)
	out := "跳过"
	if learn.SameSite(a, b) {
		out = "同源"
	}
	d.add("host", "先看部署", "routeKind", "func SameSite", "这里的 shop 是教学用的短名。路由挑选出部署，还需确认请求真正去往何处。", a.Scheme+"，"+a.Host)
	d.add("user", "拒绝额外用户信息", "unconnected", "a.UserInfo || b.UserInfo", "地址含有用户名或口令时，不能仅凭地址末端看起来正确就把授权加进去。", fmt.Sprintf("含用户信息 %t", b.UserInfo))
	d.add("port", "比较有效端口", "candidate", "port(a) == port(b)", "相同的主机名并不能证明是相同服务。补齐缺省端口后才比较协议、主机和端口。", out)
}

func (d *example) authpickExample(mode string) {
	states := map[string][]string{"absent": {"absent", "account"}, "broken": {"invalid", "account"}, "ready": {"api-key", "account"}, "none": {"absent", "absent"}}[mode]
	d.Input = "两种候选 " + strings.Join(states, "、")
	chosen := learn.ResolveChoice(states)
	d.add("inspect", "按序处理", "authorize", "range states", "先看当前候选。只有明确未配置才继续，不能把当前连接的故障解释为允许改走另一条路。", states[0])
	d.add("missing", "区分空缺与损坏", "apiKey", "case \"absent\":", "名称没有对应的值可以让后备来源接手，已经读到的值格式错误则返回错误。", fmt.Sprintf("尝试下一项 %t", states[0] == "absent"))
	d.add("choice", "把决定交给请求层", "account", "return state", "账号来源还会带撤销信号和拒绝回调。这里只展示选择结果，全程不需要展示任何内容。", chosen)
}

func (d *example) recordcopyExample(mode string) {
	before := map[string]string{"price": "7"}
	after := learn.CopyFields(before)
	d.Input = "已提交一项，单价 7"
	switch mode {
	case "copy":
		after["price"] = "8"
	case "add":
		after["tax"] = "1"
	case "remove":
		delete(after, "price")
	}
	out := fmt.Sprintf("原表 %d 项，副本 %d 项", len(before), len(after))
	if mode == "copy" {
		out = "旧 " + before["price"] + "，新 " + after["price"]
	}
	d.add("current", "获取当前版本", "modifyRecord", "func CopyFields", "拿到当前状态后先生成独立副本。对映射只做变量赋值，两个变量还是指向同一份数据。", fmt.Sprintf("原表单价 %s", before["price"]))
	d.add("mutate", "只改工作副本", "enqueue", "out[key] = value", "只有这一笔变更成功提交后，下一位写入者才能把它当作读取起点。此处尚未发布副本。", fmt.Sprintf("副本现有 %d 项", len(after)))
	d.add("notify", "核对两份内容", "notifyRecordUpdated", "return out", "如果副本里的变化提前出现在原表，说明没有隔离两次写入。提交完成后才可以通知监听者。", out)
}

func (d *example) flowownerExample(mode string) {
	methods := []string{"manual", "host"}
	if mode == "missing" {
		methods = nil
	}
	method := ""
	if mode == "unknown" {
		method = "other"
	}
	busy := mode == "busy"
	d.Input = fmt.Sprintf("方法 %v，已有申请 %t", methods, busy)
	out := learn.AcceptFlow(methods, method, busy)
	d.add("register", "一个键登记一种流程", "registerFlow", "len(methods) == 0", "可选方法由对应提供方给出。没有登记流程时，界面上连默认方法都不应出现。", fmt.Sprintf("%d 种可选方法", len(methods)))
	d.add("select", "公开方法与状态", "entry", "method == \"\"", "调用方不指定方法时使用公开列表中的第一项。显式选择的名称必须在这张表里。", fmt.Sprintf("指定了方法 %t", method != ""))
	d.add("occupy", "尝试占用当前键", "begin", "if running", "检查方法后再查运行名额。这里的互斥范围是当前记录，另一个键可以同时进行。", out)
}

func (d *example) authcommitExample(mode string) {
	mine := 2
	if mode == "old" {
		mine = 1
	}
	committing := mode == "inflight"
	cancelled := mode == "stop" || committing
	d.Input = fmt.Sprintf("当前尝试 2，回调来自 %d", mine)
	out := learn.CommitGate(2, mine, cancelled, committing)
	d.add("identity", "比较尝试实例", "commit", "active != mine", "两次请求可能使用完全相同的键和方法。额外核对本次申请的身份才能排除旧回调。", fmt.Sprintf("来自本次 %t", mine == 2))
	d.add("phase", "检查写入是否开始", "cancel", "if committing", "取消发生在进入提交以前，可以结束等待。提交已经开始时，应当等到这笔写入给出结果。", fmt.Sprintf("已进入提交 %t", committing))
	d.add("withdraw", "决定向谁报告", "withdrawn", "if cancelled", "离开的请求可以立即收到取消。后续返回的旧工作即使成功也不能进入新的记录。", out)
}

func (d *example) authproofExample(mode string) {
	changed := mode != "previous" && mode != "cancel"
	present := mode != "deleted"
	d.Input = fmt.Sprintf("本轮变更 %t，记录仍在 %t", changed, present)
	out := learn.ProveGrant(mode == "cancel", false, changed, present)
	d.add("observe", "跟踪本轮更新", "observed", "func ProveGrant", "只记录目标键在本次运行期间是否有过变更。无关的记录写入不会给本次提供证据。", fmt.Sprintf("收到更新 %t", changed))
	d.add("confirm", "核对最后状态", "NOT_COMMITTED", "!changed || !present", "旧记录可能在开始前就存在。即使中间写入过，后来删除也会使这次结算失去依据。", fmt.Sprintf("结束时仍在 %t", present))
	d.add("finish", "释放名额并发布", "settle", "return \"授权成功\"", "先处理用户取消和运行故障，再用两项证据判断是否成功。通知时另一个调用可以开始。", out)
}

func (d *example) shellnamesExample(mode string) {
	names := []string{"LANG", "SHOP_SLOT", "TERM"}
	blocked := map[string]string{"named": "SHOP_SLOT", "lower": "shop_slot"}[mode]
	d.Input = "常规过滤后 " + strings.Join(names, "，")
	out := learn.PublicNames(names, blocked)
	d.add("source", "检查额外声明", "apiKeyEnv", "func PublicNames", "部署用环境引用查到指定来源。自定义的名字未必包含常见敏感词，需要额外记录它。", fmt.Sprintf("已声明额外名字 %t", blocked != ""))
	d.add("rule", "对名称做补充过滤", "SENSITIVE_ENV_PATTERN", "strings.EqualFold", "原版会过滤若干常见模式。课程还会比较宿主主动声明的别名，避免漏掉大小写变体。", fmt.Sprintf("再移除 %d 项", len(names)-len(out)))
	d.add("child", "交出新的环境副本", "scrubbedParentEnv", "out = append(out, name)", "对外只展示保留下来的名称，原始值无须进入例子。实际测试会让 Bash 回答一个存在性问题。", strings.Join(out, "，"))
}
