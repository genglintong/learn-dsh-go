package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"github.com/rivo/uniseg"
	"slices"
	"strings"
)

func (d *example) directoryExample(mode string) error {
	modes := map[string][]string{
		"listingpath":    {"prefix", "port", "invalid"},
		"firstrow":       {"normal", "repeat", "empty"},
		"modelinputs":    {"mixed", "text", "speech", "unknown"},
		"clientgate":     {"allowed", "upgrade", "unknown", "builtin"},
		"modellabel":     {"pair", "long", "hidden"},
		"modellayer":     {"vision", "plain", "small"},
		"modeloverride":  {"valid", "conflict", "fixed"},
		"offered":        {"offer", "omit", "blocked", "passthrough"},
		"listscope":      {"keep", "changed", "host", "out"},
		"listwait":       {"cold", "hit", "stale", "logout"},
		"latecatalog":    {"late", "offline", "newer"},
		"accountoptions": {"normal", "noage", "zerowait", "fraction"},
		"accountsend":    {"ready", "upgrade", "loggedout", "foreign"},
		"modelpicker":    {"shown", "defaults", "none"},
		"fileowner":      {"reuse", "key", "epoch", "variant"},
		"toolroute":      {"all", "push", "base"},
		"accountfailure": {"quota", "rejected", "gone", "busy"},
		"signouttask":    {"pending", "other", "idle"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown directory mode")
	}
	switch d.Sample {
	case "listingpath":
		d.listingpathExample(mode)
	case "firstrow":
		d.firstrowExample(mode)
	case "modelinputs":
		d.modelinputsExample(mode)
	case "clientgate":
		d.clientgateExample(mode)
	case "modellabel":
		d.modellabelExample(mode)
	case "modellayer":
		d.modellayerExample(mode)
	case "modeloverride":
		d.modeloverrideExample(mode)
	case "offered":
		d.offeredExample(mode)
	case "listscope":
		d.listscopeExample(mode)
	case "listwait":
		d.listwaitExample(mode)
	case "latecatalog":
		d.latecatalogExample(mode)
	case "accountoptions":
		d.accountoptionsExample(mode)
	case "accountsend":
		d.accountsendExample(mode)
	case "modelpicker":
		d.modelpickerExample(mode)
	case "fileowner":
		d.fileownerExample(mode)
	case "toolroute":
		d.toolrouteExample(mode)
	case "accountfailure":
		d.accountfailureExample(mode)
	case "signouttask":
		d.signouttaskExample(mode)
	}
	return nil
}

func (d *example) listingpathExample(mode string) {
	base := map[string]string{"prefix": "https://shop.invalid/anthropic/v1", "port": "http://127.0.0.1:8040/test", "invalid": "/anthropic"}[mode]
	d.Input = base
	dst := learn.DirectoryURL(base)
	out := dst
	if out == "" {
		out = "拒绝地址"
	}
	d.add("service", "先选择部署", "resolveAccountOptions", "func DirectoryURL", "把宿主给出的推理地址作为唯一入口。不能把另一个项目配置的域名当成目录服务。", base)
	d.add("origin", "验证来源", "modelListingURL", "u.Hostname()", "绝对地址保留协议、主机和端口。路径只决定推理接口，不能原样拼到查询前面。", fmt.Sprintf("能否定位来源 %t", dst != ""))
	d.add("read", "构造 GET 目标", "requestModelListing", "u.Host + \"/models\"", "本步只生成地址。真正发送前仍要取得授权，发生重定向时也不能把请求头交给下一站。", out)
}

func (d *example) firstrowExample(mode string) {
	ids := map[string][]string{"normal": {"fast", "shop"}, "repeat": {"fast", "", "shop", "fast"}, "empty": {"", ""}}[mode]
	d.Input = fmt.Sprintf("%q", ids)
	kept, n := learn.FirstModels(ids)
	label := strings.Join(kept, "、")
	if label == "" {
		label = "没有模型"
	}
	out := fmt.Sprintf("%s，跳过 %d 行", label, n)
	d.add("rows", "逐行检查身份", "fieldsOf", "func FirstModels", "先把对象中的编号取出来。这里用空字符串代表一行中取不出有效编号的情况。", d.Input)
	d.add("first", "记住第一次出现", "parseModelListing", "seen[id] = true", "模型编号有顺序。使用集合判重，使用切片保存展示顺序，这两份数据各有用途。", label)
	d.add("result", "把有效行交下游", "refusals", "len(ids) - len(kept)", "先保留身份，再解释消息协议。没有合法行时实际解析器将告诉加载器整份结果无效。", out)
}

func (d *example) modelinputsExample(mode string) {
	inputs := []string{"image", "audio", "image", "text"}
	var outputs []string
	if mode == "text" {
		inputs = nil
	}
	if mode == "speech" {
		outputs = []string{"audio"}
	}
	d.Input = fmt.Sprintf("输入 %v，输出 %v，有协议 %t", inputs, outputs, mode != "unknown")
	accepted := learn.UsableInputs(mode != "unknown", inputs, outputs)
	out := strings.Join(accepted, "、")
	if out == "" {
		out = "拒绝调用"
	}
	d.add("known", "保留认识的输入", "knownModalities", "name == \"text\"", "展示层可能认识更多种媒体。推理层只保留能序列化的输入，按首次出现排序。", fmt.Sprintf("输入候选 %v", inputs))
	d.add("default", "区别缺省和错误", "capacity", "if inputs == nil", "输入没填时允许文本。类似地，容量未填可以继承，填了非正数却必须判成错误。", fmt.Sprintf("输入字段缺省 %t", inputs == nil))
	d.add("protocol", "验证能否回答", "capabilitiesOf", "!slices.Contains(outputs, \"text\")", "请求还能不能用取决于输出和协议。只支持语音回答时，课程的文本解析器接不住。", out)
}

func (d *example) clientgateExample(mode string) {
	minimum := map[string]string{"allowed": "v0.2.3-alpha.2", "upgrade": "v0.2.3-alpha.10"}[mode]
	known := mode == "builtin"
	d.Input = fmt.Sprintf("内建 %t，要求 %q", known, minimum)
	out := learn.ClientGate(known, "v0.2.3-alpha.3", minimum)
	d.add("minimum", "取产品要求", "requirementOf", "if minimum == \"\"", "客户端只读取本产品的要求。没有字段和字段存在但版本写错，在协议里是两种输入。", d.Input)
	d.add("version", "比较预发布编号", "gateOf", "semver.Compare", "数字标识按整数比较，十排在三之后。先检查版本合法性，之后才允许排序。", "本机 v0.2.3-alpha.3")
	d.add("admit", "记录准入结果", "refuseListedModel", "return \"请升级\"", "调用前使用这个判定。版本太低时给升级提示，不能识别的能力不能伪装成网络超时。", out)
}

func (d *example) modellabelExample(mode string) {
	raw := strings.Repeat("e\u0301", 12)
	if mode == "long" {
		raw += "x"
	}
	if mode == "hidden" {
		raw = "abc\u202e"
	}
	d.Input = fmt.Sprintf("%q", raw)
	value := learn.SafeBadge(raw)
	out := "丢弃标签"
	if value != "" {
		out = fmt.Sprintf("显示 %d 个字素", uniseg.GraphemeClusterCount(value))
	}
	d.add("units", "取出标签字符串", "badgeText", "func SafeBadge", "先看原始输入中有几个码点。一个字母和它的重音符号可能分开编码，却只占一个字素。", fmt.Sprintf("%d 个码点", len([]rune(raw))))
	d.add("clean", "验证每种语言的值", "localizedBadgeText", "unicode.IsControl", "翻译文本需要和单个标签一样经过检查。这里先检查控制符，进阶练习还会处理不可见字符。", fmt.Sprintf("有方向控制符 %t", strings.ContainsRune(raw, 0x202e)))
	d.add("limit", "按可见单元计长", "badgeOf", "uniseg.GraphemeClusterCount", "完整标签超过十二个字素时只移除提示标签，不能因为展示字段错误就让推理不可用。", out)
}

func (d *example) modellayerExample(mode string) {
	vision := mode != "plain"
	remote := 4096
	if mode == "small" {
		remote = 300
	}
	d.Input = fmt.Sprintf("远端 %d，路线 2048，支持图片 %t", remote, vision)
	limit, pixels := learn.ApplyListing(remote, 2048, 512, vision)
	out := fmt.Sprintf("输出 %d，图片 %d", limit, pixels)
	d.add("inherit", "清理旧的能力", "layered", "if !vision", "切到文本时要同时取消旧图片配置。预算没有变成零，就可能继续触发不应该发生的压缩。", fmt.Sprintf("剩余图片预算 %d", pixels))
	d.add("cap", "合并两个上限", "listed", "min(remote, ceiling)", "生成上限同时受远端和本地限制。只有远端声明了有效值时才取其中较小的一个。", fmt.Sprintf("输出上限 %d", limit))
	d.add("effective", "交给执行适配器", "modelInfo", "return limit, oldPixels", "这里仍未计算上下文还装得下多少历史。输出数量和图片输入分别交给不同的消费者。", out)
}

func (d *example) modeloverrideExample(mode string) {
	pixels := 0
	if mode != "valid" {
		pixels = 64
	}
	d.Input = fmt.Sprintf("窗口 12000，像素 %d，允许图片 %t", pixels, mode == "fixed")
	v, ok := learn.TryWindow(8700, 12000, pixels, mode == "fixed")
	word := "恢复"
	if ok {
		word = "采用"
	}
	out := fmt.Sprintf("%s %d", word, v)
	d.add("parse", "解析单条覆盖", "resolveOverride", "func TryWindow", "先把用户提供的字段读成候选值。字段本身都合法，也不能说明合并以后一定合法。", d.Input)
	d.add("merge", "验证字段组合", "withOverride", "invalidBudget :=", "只有在实际模型支持图片时像素预算才有意义，不能把合法数字单独写进现有对象。", fmt.Sprintf("整体通过 %t", ok))
	d.add("report", "保留能用的模型", "discovered", "return previous, false", "发生冲突时窗口也回退。原版会把覆盖失败提示给配置界面，模型仍可以继续使用。", out)
}

func (d *example) offeredExample(mode string) {
	id := map[string]string{"offer": "new", "omit": "fast", "blocked": "shop", "passthrough": "outside"}[mode]
	d.Input = "目标 " + id
	known := []string{"shop", "fast"}
	out := learn.ModelUse(id, []string{"new"}, known, map[string]string{"shop": "请升级"})
	d.add("visible", "查看可选项", "resolveListedCatalog", "slices.Contains(offered, id)", "当前选择器按远端可用项展示。没有显示某个模型，不能据此给恢复中的会话返回错误。", fmt.Sprintf("选择器可见 %t", id == "new"))
	d.add("known", "查内建记录", "resolution", "slices.Contains(known, id)", "内建模型被目录省略时仍有一份本地能力记录。某个条目也可能同时存在于拒绝表。", fmt.Sprintf("有内建能力 %t", slices.Contains(known, id)))
	d.add("deny", "按拒绝表决定", "refuseListedModel", "reason := denied[id]", "先检查明确的拒绝，再选择可用的能力。未知名称直通仅表示允许尝试，不能证明服务一定支持。", out)
}

func (d *example) listscopeExample(mode string) {
	before, after := "shop", "shop"
	epoch := 1
	if mode == "changed" {
		epoch = 2
	}
	if mode == "host" {
		after = "backup"
	}
	if mode == "out" {
		epoch = 0
	}
	d.Input = fmt.Sprintf("来源 %s → %s，授权 1 → %d", before, after, epoch)
	same := learn.ReuseListing(before, after, 1, epoch)
	out := "清空目录"
	if same {
		out = "复用目录"
	}
	d.add("owner", "比较授权代次", "serializeAuthHeaders", "oldEpoch <= 0", "这里用一个小整数模拟同一授权的归属。读者可以观察归属变化，无须输入任何凭据。", fmt.Sprintf("同一授权 %t", epoch == 1))
	d.add("address", "还要检查地址", "view", "before == after", "同一个账号可以在不同的部署上看到不同的模型。只按登录状态保存全局目录会串用数据。", fmt.Sprintf("同一来源 %t", before == after))
	d.add("invalidate", "决定是否失效", "rescope", "oldEpoch == nextEpoch", "只有地址和非空授权都匹配时才能直接使用旧值。失效操作还会让尚未完成的写回作废。", out)
}

func (d *example) listwaitExample(mode string) {
	age := 9
	if mode == "stale" {
		age = 10
	}
	signed, settled := mode != "logout", mode != "cold"
	d.Input = fmt.Sprintf("登录 %t，已结束首轮 %t，年龄 %d", signed, settled, age)
	out := learn.ListingAction(signed, settled, age, 10)
	d.add("wait", "区分等待者", "abandonable", "if !settled", "首次打开还没有可展示的结果，调用方可以放弃自己的等待，其他读者仍共享加载任务。", fmt.Sprintf("需要首次等待 %t", signed && !settled))
	d.add("clock", "检查已有结果", "view", "age >= maxAge", "到期的瞬间就要刷新。这里使用上次请求结束的时间，慢请求进行中的时间不算缓存年龄。", fmt.Sprintf("已到刷新边界 %t", age >= 10))
	d.add("start", "返回或加载", "start", "return \"先返回再刷新\"", "有结果时不把刷新时间加到列表的响应上。真实加载器还会把同时到达的刷新合并。", out)
}

func (d *example) latecatalogExample(mode string) {
	generation, active := 2, 2
	if mode == "late" {
		generation = 1
	}
	incoming := map[string]string{"late": "A", "offline": "", "newer": "C"}[mode]
	d.Input = fmt.Sprintf("当前 B，活动代次 %d，完成代次 %d", active, generation)
	v := learn.CommitListing(generation, active, incoming, "B", mode != "offline")
	out := "保留 " + v
	if v == "C" {
		out = "更新为 C"
	}
	d.add("guard", "检查结果归属", "start", "generation != active", "请求开始就记住代次，提交时再和当前代次比较。即使网络库忽略取消，这层判断仍然有效。", d.Input)
	d.add("preserve", "失败时保留旧值", "schedule", "if !ok", "失败不会擦掉已有的成功目录。真实实现仍记录请求结束的时间，以免每次打开都重新请求。", fmt.Sprintf("本次成功 %t", mode != "offline"))
	d.add("commit", "通知读者", "refresh", "return incoming", "成功且仍属于本轮才有权替换结果。退出时的目录清空由另一条失效路径负责通知界面。", out)
}

func (d *example) accountoptionsExample(mode string) {
	wait, age := 5000.0, 600000.0
	switch mode {
	case "noage":
		age = 0
	case "zerowait":
		wait = 0
	case "fraction":
		age = 0.5
	}
	d.Input = fmt.Sprintf("请求 %g 毫秒，缓存 %g 毫秒", wait, age)
	ok := learn.ReadTiming(wait, age)
	out := "拒绝配置"
	if ok {
		out = "接受配置"
	}
	d.add("time", "独立检查两个时限", "resolveListingTiming", "wait > 0", "网络请求必须有正的时间预算。把超时设为零会让首次等待失去明确的截止条件。", d.Input)
	d.add("settings", "装配目录配置", "resolveAccountOptions", "age == math.Trunc(age)", "缓存寿命按非负整数毫秒记录。Go 端还要保证换成纳秒后能装进时间间隔类型。", fmt.Sprintf("配置合法 %t", ok))
	d.add("idle", "检查后台行为", "schedule", "age >= 0", "缓存寿命为零会使下次读取时触发更新，但不能让后台计时器无间隔循环请求。", out)
}

func (d *example) accountsendExample(mode string) {
	signed, allowed := mode != "loggedout", mode != "foreign"
	refusal := ""
	if mode == "upgrade" {
		refusal = "请升级"
	}
	d.Input = fmt.Sprintf("登录 %t，目标受信 %t，拒绝原因 %q", signed, allowed, refusal)
	out := learn.AdmitCall(signed, refusal, allowed)
	d.add("gate", "读取本轮结果", "prepareCall", "if refusal != \"\"", "每轮先取当前视图。已有明确拒绝就不进入推理，不能寄希望于下一次自动重试。", d.Input)
	d.add("destination", "单独核对目标", "requestCredential", "if !allowed", "拿到目录只说明先前允许查询那个地址。推理地址也需要在授权范围之内。", fmt.Sprintf("本轮允许取授权 %t", signed && allowed && refusal == ""))
	d.add("send", "获得单次请求权限", "resolveAuth", "return \"发送\"", "一次调用共享该授权，后面的调用需要重新申请。登录失效时不能偷偷切换到另一种计费方式。", out)
}

func (d *example) modelpickerExample(mode string) {
	entry := learn.PickerModel{ID: "shop"}
	if mode == "shown" {
		entry.Name = "商店模型"
		entry.Limit = 1234
	}
	d.Input = fmt.Sprintf("存在授权 %t，名称 %q，输出 %d", mode != "none", entry.Name, entry.Limit)
	rows := learn.PickerRows(mode != "none", []learn.PickerModel{entry}, 256000)
	out := "空列表"
	if len(rows) > 0 {
		out = fmt.Sprintf("%s，输出 %d", rows[0].Name, rows[0].Limit)
	}
	d.add("visibility", "先检查可见性", "discoverModels", "if !signed", "目录里留有上次的模型也不能直接展示。必须先确认当前用户仍然有这条路线的授权。", fmt.Sprintf("可选 %d 项", len(rows)))
	d.add("name", "补显示名称", "catalogModelInfo", "m.Name = m.ID", "选择器要有可读名称。远端没有写显示名就使用编号，不能修改共享记录里的原值。", d.Input)
	d.add("limit", "补请求上限", "modelInfo", "m.Limit = fallback", "课程控制器多给一个有效上限方便观察。原版分成列选项与解析选中模型两个调用。", out)
}

func (d *example) fileownerExample(mode string) {
	first := learn.UploadOwner{Root: "shop", Header: "account", Variant: "small", Epoch: 1}
	next := first
	switch mode {
	case "key":
		next.Header = "api"
	case "epoch":
		next.Epoch++
	case "variant":
		next.Variant = "large"
	}
	d.Input = fmt.Sprintf("目标 %s，方式 %s，代次 %d，版本 %s", next.Root, next.Header, next.Epoch, next.Variant)
	out := "重新上传"
	if learn.ShareUpload(first, next) {
		out = "复用文件"
	}
	d.add("root", "按部署定位", "fileScope", "old.Root == \"\"", "文件编号由远端服务签发。只要部署发生变化，原来的编号就不能保证能在新地址下读取。", d.Input)
	d.add("scope", "隔离认证路线", "deepSeekFileScope", "old.Header == \"\"", "请求头种类也影响计费归属。这里使用公开的路线名和模拟代次，真实索引只持久化摘要。", fmt.Sprintf("同一授权范围 %t", next.Header == first.Header && next.Epoch == first.Epoch))
	d.add("variant", "比对图像版本", "request", "old == next", "一个附件可以为不同模型产生多个缩放版本。服务范围和图像版本都相同才可能复用。", out)
}

func (d *example) toolrouteExample(mode string) {
	policy := map[string]string{"all": "in-history", "push": "addition-only", "base": "leading-only"}[mode]
	d.Input = policy + "，加入、移除、再加入"
	changes := []string{"+", "-", "+"}
	after := learn.ToolProjection(policy, changes[:2])
	last := learn.ToolProjection(policy, changes)
	out := "重建声明表"
	if len(last) > 0 {
		out = "保留 " + strings.Join(last, "")
	}
	d.add("capability", "选择更新协议", "projectToolUpdates", "func ToolProjection", "先查本轮能力。三个分支读取同一组已记录的变动，不能为了某个模型重写会话里的原始历史。", policy)
	d.add("remove", "演算第二次变动", "rebaseAdditionOnlyHistory", "change == \"-\"", "一个工具从可用变成不可用。只能表达新增的路线在这里重建基线，过去的激活记录随之退出请求。", fmt.Sprintf("移除后保留 %q", strings.Join(after, "")))
	d.add("reactivate", "再次启用同名工具", "serialize", "retained = append(retained, change)", "完整历史保留三次变动。只能新增的路线保留最后的加入。开头声明路线只发送当前工具表。", out)
}

func (d *example) accountfailureExample(mode string) {
	code := map[string]string{"quota": "QUOTA", "busy": "限流", "rejected": "拒绝", "gone": "拒绝"}[mode]
	status := map[string]int{"quota": 402, "busy": 429, "rejected": 401, "gone": 401}[mode]
	d.Input = fmt.Sprintf("HTTP %d，%s", status, code)
	message, reject := learn.AccountResult(mode == "gone", code, status)
	step := "保留授权"
	if reject {
		step = "撤销授权"
	} else if mode == "gone" {
		step = "保留现状"
	}
	out := message + "，" + step
	d.add("wire", "解释本次响应", "onRequestError", "code == \"QUOTA\"", "额度不足既可能来自 HTTP 状态，也可能在成功连接的事件流里出现，先规范成同一错误类别。", d.Input)
	d.add("owner", "确认是否仍属于当前授权", "signedOutMidRequest", "if revoked", "先退出后返回的旧错误要按已经退出处理。它不能让一份新授权也跟着被撤销。", fmt.Sprintf("此前已经退出 %t", mode == "gone"))
	d.add("failure", "分开报告与清理", "auth.onRequestError", "if status == 401", "映射给用户的错误码和交给授权服务的撤销动作分开返回，普通限流不触发退出。", out)
}

func (d *example) signouttaskExample(mode string) {
	running := mode != "idle"
	provider := "deepseek-account"
	if mode == "other" {
		provider = "deepseek-official"
	}
	d.Input = fmt.Sprintf("运行 %t，路线 %s，待处理 2 条", running, provider)
	stop, n := learn.CancelMember(running, provider, 2)
	word := "不干预"
	if stop {
		word = "取消本轮"
	}
	out := fmt.Sprintf("%s，保留 %d 条", word, n)
	d.add("task", "只看运行中的路线", "isRunningAccountTask", "func CancelMember", "检查的是正在运行的任务及其最近一次请求归属。不能把整个工作区打开的会话一起取消。", d.Input)
	d.add("cancel", "决定是否中断", "cancelAccountTasks", "cancel := running", "账号任务可能正在等工具返回，此时根本没有活动的模型请求，取消必须能传给工具。", fmt.Sprintf("发出退出信号 %t", stop))
	d.add("inbox", "结束后仍有工作", "installAccountTaskCancellation", "return cancel, pending", "取消本次执行不等于清空收件箱。关闭工作报告，让下次激活时仍能取回待处理的消息。", out)
}
