package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) accountExample(mode string) error {
	modes := map[string][]string{
		"serviceorigin": {"online", "closed", "local", "path"},
		"returnport":    {"explicit", "omitted", "ipv6"},
		"fieldscope":    {"plain", "extra", "extraeq"},
		"replylayers":   {"ready", "broken", "expire", "early"},
		"onebrowser":    {"browser", "writing", "failed"},
		"smallerclock":  {"host", "remote", "spent"},
		"browserpath":   {"same", "other", "rewrite", "wrong"},
		"callbackgate":  {"first", "again", "duplicate", "wrong"},
		"devicecycle":   {"empty", "present", "broken"},
		"profileonce":   {"first", "alternate", "email", "empty"},
		"exactwallet":   {"exact", "tiny", "invalid", "unsupported"},
		"noticeroute":   {"known", "dismiss", "external"},
		"grantturn":     {"same", "newer", "changed"},
		"watchpriority": {"later", "quiet", "identity"},
		"revokebackoff": {"start", "retry", "stop"},
		"hostsession":   {"active", "overridden", "old", "target"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown account mode")
	}
	switch d.Sample {
	case "serviceorigin":
		d.serviceoriginExample(mode)
	case "returnport":
		d.returnportExample(mode)
	case "fieldscope":
		d.fieldscopeExample(mode)
	case "replylayers":
		d.replylayersExample(mode)
	case "onebrowser":
		d.onebrowserExample(mode)
	case "smallerclock":
		d.smallerclockExample(mode)
	case "browserpath":
		d.browserpathExample(mode)
	case "callbackgate":
		d.callbackgateExample(mode)
	case "devicecycle":
		d.devicecycleExample(mode)
	case "profileonce":
		d.profileonceExample(mode)
	case "exactwallet":
		d.exactwalletExample(mode)
	case "noticeroute":
		d.noticerouteExample(mode)
	case "grantturn":
		d.grantturnExample(mode)
	case "watchpriority":
		d.watchpriorityExample(mode)
	case "revokebackoff":
		d.revokebackoffExample(mode)
	case "hostsession":
		d.hostsessionExample(mode)
	}
	return nil
}

func (d *example) serviceoriginExample(mode string) {
	raw := map[string]string{"online": "https://shop.invalid", "closed": "http://127.0.0.1:4010", "local": "http://127.0.0.1:4010", "path": "https://shop.invalid/status"}[mode]
	allow := mode == "local"
	d.Input = raw
	ok := learn.HostService(raw, allow)
	d.add("config", "读取部署选择", "Config", "func HostService", "部署由宿主确定。每个服务分别选择一个来源，只有本机测试才需要回环开关。", fmt.Sprintf("启用回环 HTTP %t", allow))
	d.add("address", "检查根地址", "platformOrigin", "u.EscapedPath()", "把路径当作配置的一部分会改变后续接口的含义。先检查服务根，再交给固定路由。", fmt.Sprintf("带路径 %t", mode == "path"))
	d.add("origin", "交给对应服务", "inferenceOrigin", "return allow", "平台通过检查只代表可以连接该平台。向推理地址交付时还要重新验证目标。", map[bool]string{true: "允许调用", false: "拒绝调用"}[ok])
}

func (d *example) returnportExample(mode string) {
	raw := map[string]string{"explicit": "http://localhost:80", "omitted": "http://localhost", "ipv6": "http://[::1]:9100/"}[mode]
	d.Input = raw
	port := learn.ReplyPort(raw)
	out := "不创建尝试"
	if port > 0 {
		out = fmt.Sprintf("回到端口 %d", port)
	}
	d.add("origin", "读取回调来源", "startSignIn", "func ReplyPort", "登录窗口需要一个已经启动的本机监听器。先用原始字符串确认调用方指定了哪一个。", raw)
	d.add("port", "检查显式的端口", "loginOrigin", "strconv.ParseUint", "解析成数字时限制位数并排除零。即使协议的默认值能猜到，也不替调用者填写。", fmt.Sprintf("解析结果 %d", port))
	d.add("redirect", "决定能否拼接", "redirectUri", "return int(port)", "只有可信的回环端口才能拼入返回地址，登录初始化与后面的交换要复用这个地址。", out)
}

func (d *example) fieldscopeExample(mode string) {
	base := []string{"size=M", "tone=red"}
	extra := map[string][]string{"extra": {"tone=blue"}, "extraeq": {"style=a=b"}}[mode]
	out := learn.OverlayPairs(base, extra)
	d.Input = strings.Join(base, "，")
	d.add("base", "取基础字段", "platformHeaders", "func OverlayPairs", "练习用服装属性代替请求头。合并前先校验部署字段，不让用户手工注入认证头。", strings.Join(base, "，"))
	d.add("split", "只分第一个等号", "mergePlatformCookies", "strings.Cut", "后面的等号可以是值的一部分。已有键只更新内容，接入新键才会多一个位置。", fmt.Sprintf("覆盖层 %d 项", len(extra)))
	d.add("overlay", "生成账号层副本", "accountRequestHeaders", "out = append", "输出沿首次出现的顺序。其他请求仍然能使用没有被修改的基础层，两个作用域互不干扰。", strings.Join(out, "，"))
}

func (d *example) replylayersExample(mode string) {
	status, outer, biz, signed := 200, 0, 0, true
	switch mode {
	case "broken":
		biz = 1
	case "expire":
		outer = 40003
	case "early":
		status = 401
		signed = false
	}
	d.Input = fmt.Sprintf("HTTP %d，外层 %d，业务 %d", status, outer, biz)
	out := learn.PlatformReply(status, outer, biz, signed)
	d.add("http", "从 HTTP 状态开始", "platformRequest", "if status == 401", "错误发生时先确认本次请求是否有账号授权。匿名请求遭拒时没有可以删除的登录。", fmt.Sprintf("HTTP %d，带授权 %t", status, signed))
	d.add("outer", "检查平台码", "AccountUnauthorizedError", "outer == 40003", "即使收到了成功的 HTTP 响应，平台仍可能明确报告当前授权已经过期。", fmt.Sprintf("平台码 %d", outer))
	d.add("business", "最后检查业务码", "biz_code", "business != 0", "两个返回码都成功，业务值才有意义。这里保留稳定分类，避免把完整返回体转交给日志。", out)
}

func (d *example) onebrowserExample(mode string) {
	phase := map[string]string{"browser": "waiting-browser", "writing": "committing", "failed": "failed"}[mode]
	d.Input = "第二次点击时处于 " + phase
	out := learn.LoginAction(phase)
	d.add("attempt", "查当前尝试", "startSignIn", "switch phase", "第二个点击先查正在运行的阶段。页面有两次点击，底层却可能只需要一轮授权交换。", phase)
	d.add("join", "选择旧尝试或新尝试", "attempt", "case \"initializing\"", "第一次启动的流程只占一份名额，初始化、等待、交换和提交四个阶段都保持这个名额。", fmt.Sprintf("需要新尝试 %t", out == "new"))
	d.add("cancel", "分清复用和取消", "cancelSignIn", "return \"join\"", "提交时另一位调用者仍能复用这轮尝试，取消者此时必须等待，不能把记录写到一半。", out)
}

func (d *example) smallerclockExample(mode string) {
	spent, offered := 400, 1200
	if mode == "remote" {
		offered = 50
	}
	if mode == "spent" {
		spent = 901
	}
	d.Input = fmt.Sprintf("上限 900，初始化 %d，平台再给 %d 毫秒", spent, offered)
	left := learn.LoginWindow(900, spent, offered)
	d.add("clock", "扣掉已经用掉的时间", "attemptTimeout", "remaining := limit - spent", "本地时限从发出初始化之前算起。等待服务返回的时间不能随响应一起重置。", fmt.Sprintf("本地余量 %d 毫秒", 900-spent))
	d.add("shorter", "对齐两个时刻", "expiresAt", "offered < remaining", "平台给的是从此刻起算的时长。把两条限制放到相同的时间起点后才能决定谁先结束。", fmt.Sprintf("平台余量 %d 毫秒", offered))
	d.add("commit", "在提交前复查", "deadline", "return remaining", "选出最早失效的时刻后，浏览器等待和授权交换共用这一份时间，提交前还会再检查。", fmt.Sprintf("还剩 %d 毫秒", left))
}

func (d *example) browserpathExample(mode string) {
	home := "https://shop.invalid"
	page := home + "/dsh/authorize?ui=1"
	if mode != "same" {
		page = "https://other.invalid/dsh/authorize?ui=1"
	}
	if mode == "wrong" {
		page = home + "/dsh/other"
	}
	rewrite := mode == "rewrite" || mode == "wrong"
	d.Input = page
	target := learn.PageTarget(home, page, rewrite)
	if target == "" {
		target = "拦截页面"
	}
	d.add("given", "读取服务给的链接", "browserUrl", "u.EscapedPath()", "检查固定页面名称与来源要同时成立。页面链接可能包含查询，不要让它修改目的服务。", fmt.Sprintf("允许重写 %t", rewrite))
	d.add("boundary", "选择等待页", "authorizeUrl", "if !same", "调试部署有时需要重写。开关打开后也只会把合规的 HTTPS 地址改回已配置的平台。", fmt.Sprintf("目标部署 %s", home))
	d.add("fixed", "输出受限目标", "completionUrl", "return home +", "完成页有另一条固定路径，不能混作等待页。正式回调中的临时字段不进入本演示。", target)
}

func (d *example) callbackgateExample(mode string) {
	states, free, match := 1, mode != "again", mode != "wrong"
	if mode == "duplicate" {
		states = 2
		free = false
	}
	d.Input = fmt.Sprintf("GET，状态字段 %d 个，匹配 %t", states, match)
	status := learn.CallbackDecision("GET", states, 1, match, free)
	out := "允许交换"
	if status != 0 {
		out = fmt.Sprintf("返回 %d", status)
	}
	d.add("route", "先选监听器", "receivedOrigin", "func CallbackDecision", "假定主机和路径已经匹配。回调器遇到其他路由时会先让后续处理器接手。", "进入本次登录的回调")
	d.add("input", "检查字段数量和状态", "validState", "valid :=", "重复字段有多种解释。即使两个值完全相同也拒绝请求，不允许调用方挑一个使用。", fmt.Sprintf("格式通过 %t", status != 400))
	d.add("once", "只让一人领取", "callback", "if !available", "合法请求进来时还要有领取名额。代码用同一个锁保护检查和标记，避免同时收到两次交换。", out)
}

func (d *example) devicecycleExample(mode string) {
	exists, valid := mode != "empty", mode == "present"
	d.Input = fmt.Sprintf("已有记录 %t，结构正确 %t", exists, valid)
	out := learn.DeviceStep(exists, valid)
	d.add("storage", "访问设备这条记录", "DEVICE", "func DeviceStep", "服务记录和设备记录分开。注销后下一次登录仍然能在同一宿主进程里认出设备。", fmt.Sprintf("已存在 %t", exists))
	d.add("modify", "在修改回调里决定", "deviceRecord", "if !exists", "把读取与决定放在同一次修改里。即使两人同时请求，也只会有一个调用者观察到缺失。", fmt.Sprintf("需要创建 %t", !exists))
	d.add("device", "交给授权交换", "device_id", "if !valid", "已存在但损坏的记录不能静默替换。让调用者得知存储问题，保留原记录供宿主处理。", out)
}

func (d *example) profileonceExample(mode string) {
	mobile, alt, email := mode == "first", mode == "alternate" || mode == "first", mode != "empty"
	d.Input = fmt.Sprintf("首选 %t，备用 %t，邮件 %t", mobile, alt, email)
	out := learn.ContactChoice(mobile, alt, email)
	d.add("source", "选择首个非空渠道", "projectProfile", "if mobile", "练习只展示字段是否可用。真实投影从有效对象中依次选择，完整的个人资料不会写入演示。", fmt.Sprintf("首选可用 %t", mobile))
	d.add("initial", "登录响应可附资料", "initialProfile", "if alternate", "初始资料存在时可以少发一次网络请求。使用权属于该次登录，第一次读取之后立即移除。", fmt.Sprintf("备用可用 %t", alt))
	d.add("fallback", "记录本次选择", "getProfile", "if email", "接口临时失败时，读者可以查看同一轮上一次成功的投影。切换登录后就不能再沿用了。", out)
}

func (d *example) exactwalletExample(mode string) {
	currency, value := "USD", "1.00000000000000001"
	switch mode {
	case "tiny":
		value = "-.5e-2"
	case "invalid":
		value = "NaN"
	case "unsupported":
		currency = "ABC"
	}
	d.Input = currency + " " + value
	v := learn.WalletText(currency, value)
	if v == "" {
		v = "读取失败"
	}
	d.add("currency", "核对币种", "decimal", "if currency != \"CNY\"", "余额值先保持字符串。仅支持的币种可以进入这次读取，避免把未知单位的数据带到展示层。", currency)
	d.add("text", "验证数字文本", "bonusWallets", "number.MatchString", "普通和奖励钱包要同时校验。科学记数法合法，检查语法即可，不需要把文本转成浮点数。", value)
	d.add("value", "决定是否交付", "readAccountDetail", "return amount", "一项不合法就让此次读取失败。余额不沿用旧快照，也不让一次读取错误触发退出。", v)
}

func (d *example) noticerouteExample(mode string) {
	kind, name := "app_route", "account"
	if mode == "dismiss" {
		kind, name = "dismiss", ""
	}
	if mode == "external" {
		kind, name = "open_url", ""
	}
	d.Input = "primary，" + kind
	ok := learn.NoticeAction("primary", kind, name)
	d.add("target", "看动作种类", "action", "func NoticeAction", "服务给出的动作属于有限集合。先检查按钮风格和目标结构，界面才知道如何处理。", kind)
	d.add("entry", "只影响这一条", "readNotifications", "if kind == \"dismiss\"", "合法列表里可能混入未来版本才支持的动作。逐条校验可以保留同一列表里的其他通知。", fmt.Sprintf("动作可用 %t", ok))
	d.add("content", "限制单条详情", "readNotificationContent", "return kind == \"app_route\"", "展示单条详情时还要比对请求编号。练习检查动作，真实实现同时核对了这个归属条件。", map[bool]string{true: "展示此条", false: "跳过此条"}[ok])
}

func (d *example) grantturnExample(mode string) {
	generation := 1
	if mode == "newer" {
		generation = 2
	}
	same := mode != "changed"
	d.Input = fmt.Sprintf("请求在第 1 轮发出，当前第 %d 轮", generation)
	drop := learn.RejectGeneration(1, generation, same)
	d.add("sent", "带回请求时的快照", "reject", "func RejectGeneration", "模型请求可以等很久。收到拒绝时，只知道那次请求携带的授权被拒绝，需要认出原来的一轮。", "发出时第 1 轮")
	d.add("epoch", "读取现在的代数", "rejectToken", "if sent != current", "登录变化后先前的请求就属于旧代，即使晚一步抵达的错误很明确也不能清空新记录。", fmt.Sprintf("目前第 %d 轮", generation))
	d.add("remove", "删除前复核", "expireCredential", "return stillSame", "代数只是实验里的简写。真实服务还核对本次记录，经过异步等待后再作一次决定。", map[bool]string{true: "移除授权", false: "保留授权"}[drop])
}

func (d *example) watchpriorityExample(mode string) {
	pending, incoming := "", "identity"
	if mode == "later" {
		pending, incoming = "credentials-changed", "snapshot"
	}
	d.Input = fmt.Sprintf("待取 %q，新到 %s", pending, incoming)
	out := learn.PendingRefresh(pending, incoming, mode == "identity")
	if out == "" {
		out = "无通知"
	}
	d.add("intent", "分清订阅目的", "watchExpiry", "func PendingRefresh", "通知读者刷新当前状态时可以合并。若读者要数清发生过几次过期，就要改用独立计数。", fmt.Sprintf("宿主身份订阅 %t", mode == "identity"))
	d.add("merge", "只保留一次唤醒", "observeUpdates", "if incoming == \"credentials-changed\"", "一个槽位足够提醒读者取最新状态。凭据变化比普通刷新包含更多信息，不能被覆盖。", fmt.Sprintf("原有提醒 %t", pending != ""))
	d.add("read", "交付时再读快照", "getState", "return \"snapshot\"", "只有真正需要刷新时才重新取状态。默认远端订阅忽略只涉及身份的变化，减少无效刷新。", out)
}

func (d *example) revokebackoffExample(mode string) {
	attempt := map[string]int{"start": 0, "retry": 2, "stop": 4}[mode]
	d.Input = fmt.Sprintf("已发 %d 次，最多重试 3 次", attempt)
	delay := learn.LogoutSchedule(attempt, 3, 10)
	out := fmt.Sprintf("等待 %d 毫秒", delay)
	if delay < 0 {
		out = "停止重试"
	}
	d.add("local", "先完成本地退出", "signOut", "func LogoutSchedule", "应用在本地移除授权，后台才负责通知平台。重试不会让旧授权重新变成可用状态。", "已退出")
	d.add("lifetime", "给下一轮一份新信号", "publishSignedOut", "attempt > maxRetries", "退出会终止当前授权对应的请求，后台登出另有宿主自己的存活期和次数上限。", fmt.Sprintf("还能尝试 %t", delay >= 0))
	d.add("backoff", "按失败次数计算退避", "revokeAccount", "return base <<", "第一次直接发起，第一次重试等待基础间隔，第二次翻倍。宿主一关闭，后续尝试都结束。", out)
}

func (d *example) hostsessionExample(mode string) {
	current, target, host := mode != "old", "shop", "shop"
	if mode == "overridden" {
		host = "other"
	}
	if mode == "target" {
		target, host = "other", ""
	}
	d.Input = fmt.Sprintf("原目标 shop，实际目标 %s，主机字段 %q", target, host)
	ok := learn.HostDelivery(current, "shop", target, host)
	d.add("page", "拿到页面所需的宿主视图", "getPlatformSession", "func HostDelivery", "查看用量页面需要部署的设置。示例只传来源代号，真实宿主把临时数据留在访问对象内部。", "允许的来源 shop")
	d.add("host", "复核最终请求", "readCurrentGrant", "if origin != target", "读取记录时核对签发平台。课程还会对实际请求的目标和独立主机字段做最后一次检查。", fmt.Sprintf("主机字段 %q", host))
	d.add("live", "核对交付时刻", "invalidateDetails", "if !live", "曾经获得过访问对象也可能已经退出。请求发出前再问一次原有登录是否仍然有效。", map[bool]string{true: "允许交付", false: "拒绝交付"}[ok])
}
