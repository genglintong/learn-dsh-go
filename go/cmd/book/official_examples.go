package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) officialExample(mode string) error {
	modes := map[string][]string{
		"catalogentry":   {"omitted", "blank", "mixed", "double"},
		"replacecatalog": {"none", "empty", "replace"},
		"followlisting":  {"exact", "other", "order", "suffix"},
		"absentkey":      {"missing", "spaces", "split", "valid"},
		"catalogoffer":   {"absent", "offline", "clear", "available"},
		"modellimit":     {"route", "model", "same", "higher"},
		"disabledroute":  {"implicit", "on", "retry", "normal"},
		"catalogwindow":  {"both", "window", "unknown"},
		"defaultmarker":  {"automatic", "picked", "switched"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown official mode")
	}
	switch d.Sample {
	case "catalogentry":
		d.catalogentryExample(mode)
	case "replacecatalog":
		d.replacecatalogExample(mode)
	case "followlisting":
		d.followlistingExample(mode)
	case "absentkey":
		d.absentkeyExample(mode)
	case "catalogoffer":
		d.catalogofferExample(mode)
	case "modellimit":
		d.modellimitExample(mode)
	case "disabledroute":
		d.disabledrouteExample(mode)
	case "catalogwindow":
		d.catalogwindowExample(mode)
	case "defaultmarker":
		d.defaultmarkerExample(mode)
	}
	return nil
}

func (d *example) catalogentryExample(mode string) {
	raw := map[string][]string{"omitted": nil, "blank": {}, "mixed": {"image", "text"}, "double": {"text", "text"}}[mode]
	d.Input = fmt.Sprintf("是否省略 %t，输入 %v", raw == nil, raw)
	values, ok := learn.CatalogInputs(raw)
	out := strings.Join(values, "、")
	if !ok {
		out = "配置无效"
	}
	d.add("read", "读入一行", "catalogModel", "func CatalogInputs", "只读取当前行的输入声明，保留字段是否存在。读成长度以后就很难再找回省略这个事实。", d.Input)
	d.add("validate", "验证类型和顺序", "inputModalities", "if values == nil", "省略时只接受文本。显式传入的列表必须非空，只允许文本和图片而且不应重复。", fmt.Sprintf("通过 %t", ok))
	d.add("snapshot", "生成独立切片", "imageTargetBytes", "out = append", "逐项拷贝已验证的能力。完整实现还会按图片开关补齐目标字节数，避免旧的预算留在纯文本模型上。", out)
}

func (d *example) replacecatalogExample(mode string) {
	base := []string{"flash", "pro"}
	provided := mode != "none"
	patch := []string{}
	if mode == "replace" {
		patch = []string{"store"}
	}
	d.Input = fmt.Sprintf("是否提供 %t，行数 %d", provided, len(patch))
	ids := learn.CatalogChoice(base, patch, provided)
	out := strings.Join(ids, "、")
	if len(ids) == 0 {
		out = "可选数量 0"
	}
	d.add("config", "记录键是否存在", "deepSeekConfigFields", "func CatalogChoice", "保留一个明确的存在位，这样手工写的空数组和未出现的字段才能沿不同分支向下传递。", d.Input)
	d.add("replace", "确定整表来源", "resolveModels", "if !provided", "输入没有这项时才取内建表。有这一项就读它本身，不从内建表中选出缺失的行追加回去。", fmt.Sprintf("内建 %d，采用 %d", len(base), len(ids)))
	d.add("connect", "传给提供方", "resolveAdapterOptions", "return slices.Clone(patch)", "取独立快照交给提供方。下一步根据解析后的目录和部署地址判断能否继续跟随远程更新。", out)
}

func (d *example) followlistingExample(mode string) {
	base := "https://api.deepseek.com:443/proxy"
	if mode == "other" {
		base = "https://api.deepseek.com:9443/proxy"
	}
	if mode == "suffix" {
		base = "https://api.deepseek.com.invalid"
	}
	builtin := []string{"flash", "pro"}
	actual := slices.Clone(builtin)
	if mode == "order" {
		slices.Reverse(actual)
	}
	d.Input = base
	follow := learn.FollowCatalog(base, actual, builtin)
	out := "保留本地表"
	if follow {
		out = "请求官方目录"
	}
	d.add("origin", "拆开来源", "OFFICIAL_ORIGIN", "u.Hostname()", "按主机、协议与端口一起判断来源。路径可以变化，端口不同时即使主机名相同也不合格。", base)
	d.add("order", "比较目录", "isBuiltInCatalog", "slices.Equal(actual, builtin)", "本例用有序名字代替完整字段以便观察交换顺序的后果。实际判断还会比较窗口、描述和能力等细节。", fmt.Sprintf("有序条目相等 %t", slices.Equal(actual, builtin)))
	d.add("follow", "决定是否跟随", "listed", "func FollowCatalog", "这里仅显示授权可用时的计划，不会发出网络请求。生产路径必须两个条件都通过才生成刷新设置。", out)
}

func (d *example) absentkeyExample(mode string) {
	raw := map[string]string{"missing": "", "spaces": "   ", "split": "two words", "valid": " example "}[mode]
	d.Input = fmt.Sprintf("有原始候选 %t", len(raw) > 0)
	result := learn.KeyDecision(raw)
	out := result
	if out == "ready" {
		out = "允许继续"
	}
	d.add("source", "读取指定引用", "resolveCredentialRef", "if raw == \"\"", "凭据引用已经通过授权检查。空值在读取阶段就被当作缺失，观察状态时不需要显示具体内容。", d.Input)
	d.add("syntax", "检查候选格式", "normalizeApiKey", "value := strings.TrimSpace", "只有非空原始候选才进入规范化。纯空白和中间有空格都不能用，错误中同样不应出现输入。", fmt.Sprintf("可继续 %t", result == "ready"))
	d.add("attempt", "记录结果", "missingCredential", "return \"INVALID_CREDENTIAL\"", "失败码放在调用尝试里。会话可以建立，但不合格的候选绝不能交给目录服务或推理服务。", out)
}

func (d *example) catalogofferExample(mode string) {
	allowed := mode != "absent"
	listed := mode == "clear" || mode == "available"
	remote := []string{}
	if mode == "available" {
		remote = []string{"store"}
	}
	d.Input = fmt.Sprintf("授权 %t，取得目录 %t", allowed, listed)
	rows := learn.OfferIDs(allowed, listed, []string{"flash", "pro"}, remote)
	out := strings.Join(rows, "、")
	if len(rows) == 0 {
		out = "可选数量 0"
	}
	d.add("access", "先看访问状态", "discoverModels", "if !authorized", "没有授权时即使保留了内建元数据也不能展示可选项。界面可以把恢复会话和主动选择分开处理。", d.Input)
	d.add("resolve", "检查有无列表", "connectionOf", "if listed", "离线时使用本地快照，收到一份完整空表时应该尊重这份结果，不能按行数推断请求是否成功。", fmt.Sprintf("远端条数 %d，采用远端 %t", len(remote), listed && allowed))
	d.add("offer", "投影给选择器", "offered", "func OfferIDs", "选择器只需要当前允许展示的顺序。恢复已保存的模型仍可读取另外一份解析表和拒绝原因。", out)
}

func (d *example) modellimitExample(mode string) {
	model, picked := 1200, 0
	if mode == "route" {
		model = 0
	}
	if mode == "same" {
		picked = 1200
	}
	if mode == "higher" {
		picked = 3360
	}
	d.Input = fmt.Sprintf("路由 2048，模型 %d，显式 %d", model, picked)
	n, automatic := learn.OutputCap(picked, model, 2048)
	label := "默认"
	if !automatic {
		label = "显式"
	}
	d.add("model", "寻找模型默认值", "defaultMaxTokens", "if model > 0", "先看路由和模型这两层声明。模型可以选择更小的长度，上层请求还可以显式指定自己的值。", d.Input)
	d.add("explicit", "应用本轮提议", "resolveCallWithInfo", "if picked > 0", "本轮给出正数就采用它。这里比较的是字段有没有出现，不是比较两个候选数值哪个更小。", fmt.Sprintf("采用 %d", n))
	d.add("mark", "分别保存数值和来源", "adapterDefaults", "return picked, false", "显式传入与缺省得到的值可能相同。来源标记决定下一次恢复时能否重新采用配置中的新值。", fmt.Sprintf("%d，%s", n, label))
}

func (d *example) disabledrouteExample(mode string) {
	disabled := mode != "normal"
	picked := map[string]string{"on": "high", "retry": "off"}[mode]
	d.Input = fmt.Sprintf("禁用推理 %t，显式值 %q", disabled, picked)
	effort, ok := learn.ThinkingChoice(disabled, picked)
	if !ok {
		effort = "拒绝，允许重试"
	}
	d.add("deploy", "读取部署限制", "thinking", "func ThinkingChoice", "先确认提供方是否禁止开启推理。一个模型通常支持多档强度，部署限制会缩小本轮能选择的范围。", d.Input)
	d.add("choices", "给出允许的档位", "OFF_ONLY_REASONING_EFFORTS", "if disabled {", "未指定强度时使用部署允许的默认值。显式选择和自动选择仍会带着不同来源交给会话。", map[bool]string{true: "仅 off", false: "off、low、high、max"}[disabled])
	d.add("init", "在提交状态前验证", "requested", "disabled && picked != \"off\"", "显式要求高强度和部署设置冲突时立即报错。第一次失败不能把进程锁在已经初始化的状态。", effort)
}

func (d *example) catalogwindowExample(mode string) {
	window, update := 8192, ""
	if mode == "both" {
		update = "in-history"
	}
	if mode == "unknown" {
		window = 0
	}
	d.Input = fmt.Sprintf("模型窗口 %d，声明 %q", window, update)
	n, inside := learn.WindowAndUpdate(32768, window, update)
	where := "仅开头"
	if inside {
		where = "历史内更新"
	}
	d.add("window", "按模型找窗口", "modelInfo", "if model > 0", "模型表给出了窗口就按模型预算计算。没有这一行或这一行省略窗口时使用路由默认值。", d.Input)
	d.add("policy", "读取更新策略", "systemPromptUpdate", "inHistory :=", "历史内更新必须明确打开。命中同名模型或窗口较大都不能证明它能处理对话中途新增的系统指令。", fmt.Sprintf("保留历史更新 %t", inside))
	d.add("context", "记录上下文", "requestContext", "return window, inHistory", "模型、提供方、窗口和系统指令更新方式共同决定请求上下文是否变化，强度和输出上限另记在请求头里。", fmt.Sprintf("%d，%s", n, where))
}

func (d *example) defaultmarkerExample(mode string) {
	auto, same := mode == "automatic", mode != "switched"
	d.Input = fmt.Sprintf("原值 low，代填 %t，路线相同 %t", auto, same)
	effort := learn.EffortAfterResume("low", auto, same, "max")
	d.add("restore", "还原选择", "selectionOfHeader", "if !sameRoute", "先比较提供方和模型，切换到其他模型时不能把原来模型的强度当成新模型的选择。", d.Input)
	d.add("proposal", "去除旧默认值", "requestProposal", "if automatic || old == \"\"", "重新构造提议时只删除代填字段。实际日志里的旧请求仍要能解释第一次调用为什么使用这个值。", fmt.Sprintf("继承原值 %t", same && !auto))
	d.add("resolve", "按新配置计算", "prepareCall", "return old", "再次准备请求时应用新默认值。显式选择则保持原样，在日志里可以对照两次请求的有效参数。", effort)
}
