package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) headlessExample(mode string) error {
	modes := map[string][]string{
		"oneshot":      {"short", "profile", "other"},
		"jsonflag":     {"bad", "literal", "value"},
		"taskwords":    {"join", "mixed", "none"},
		"taskpipe":     {"pipe", "direct", "blank"},
		"policytext":   {"work", "read", "ask"},
		"freshcontext": {"same", "ask", "child"},
		"grantroot":    {"allow", "prefix", "jump"},
		"adopt":        {"own", "foreign", "preset", "child"},
		"runwindow":    {"run", "old", "none"},
		"livedelta":    {"inflight", "closed", "lf"},
		"callinput":    {"number", "none", "overflow", "bad"},
		"answertext":   {"latest", "empty", "tool"},
		"retrytotal":   {"retry", "missing", "zero"},
		"utf8budget":   {"half", "full", "tiny"},
		"boundtree":    {"clip", "deep", "ok"},
		"linebudget":   {"full", "scalar", "kind"},
		"runexit":      {"done", "partial", "missing"},
		"startupfail":  {"flag", "missing", "other"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown headless mode")
	}
	switch d.Sample {
	case "oneshot":
		d.oneshotExample(mode)
	case "jsonflag":
		d.jsonflagExample(mode)
	case "taskwords":
		d.taskwordsExample(mode)
	case "taskpipe":
		d.taskpipeExample(mode)
	case "policytext":
		d.policytextExample(mode)
	case "freshcontext":
		d.freshcontextExample(mode)
	case "grantroot":
		d.grantrootExample(mode)
	case "adopt":
		d.adoptExample(mode)
	case "runwindow":
		d.runwindowExample(mode)
	case "livedelta":
		d.livedeltaExample(mode)
	case "callinput":
		d.callinputExample(mode)
	case "answertext":
		d.answertextExample(mode)
	case "retrytotal":
		d.retrytotalExample(mode)
	case "utf8budget":
		d.utf8budgetExample(mode)
	case "boundtree":
		d.boundtreeExample(mode)
	case "linebudget":
		d.linebudgetExample(mode)
	case "runexit":
		d.runexitExample(mode)
	case "startupfail":
		d.startupfailExample(mode)
	}
	return nil
}

func (d *example) oneshotExample(mode string) {
	args := []string{"headless", "--json", "查库存"}
	if mode == "profile" {
		args = []string{"--profile", "headless", "查库存"}
	}
	if mode == "other" {
		args = []string{"rpc"}
	}
	d.Input = strings.Join(args, " ")
	tail, ok := learn.RunWords(args)
	result := "交回启动器"
	if ok {
		result = strings.Join(tail, " ")
	}
	d.add("prefix", "定位第一个词", "expanded", "switch args[0]", "启动器只检查开头属于自己的部分。首词不匹配时不要继续向后搜索，正文中也可能提到命令名。", args[0])
	d.add("split", "移除命中的入口", "resolveBoot", "return args[2:], true", "显式入口消耗两个词，短写只占一个。先确认调用者确实选择这个任务应用。", fmt.Sprintf("单次任务 %t", ok))
	d.add("forward", "保留原始词序", "headlessCommand", "return args[1:], true", "余下的词还包含应用选项。这里展示转交内容，原版启动器还会分离自己的补丁选项。", result)
}

func (d *example) jsonflagExample(mode string) {
	args := []string{"--bad", "--json"}
	if mode == "literal" {
		args[0] = "--"
	}
	if mode == "value" {
		args[0] = "--session-id"
	}
	d.Input = fmt.Sprint(args)
	json := learn.WantsJSON(args)
	channel := "普通诊断"
	if json {
		channel = "机器行"
	}
	d.add("scan", "从开头预扫选项", "jsonRequested", "for i := 0", "完整解析可能在第一个坏选项就失败。先用一遍轻量扫描选择错误应该出现的通道。", d.Input)
	d.add("value", "辨别值与开关", "argument", "i++", "双横线之后按正文处理。会话标识等选项会消费下一个词，不能把取值再次当开关。", fmt.Sprintf("首词 %q", args[0]))
	d.add("route", "确定参数错误的输出", "program.error", "case \"--json\":", "如果真的请求了机器格式，启动错误也要能按行读取。预扫不负责把非法参数变合法。", channel)
}

func (d *example) taskwordsExample(mode string) {
	words := []string{"查", " 库存"}
	if mode == "mixed" {
		words[0] = "-"
	}
	if mode == "none" {
		words = nil
	}
	d.Input = fmt.Sprintf("正文词 %q", words)
	value, ok := learn.TaskWords(words)
	result := value
	if !ok {
		result = "拒绝"
	} else if value == "-" {
		result = "从管道读"
	}
	d.add("dash", "确定占位符能否单用", "program.args", "if word == \"-\"", "多个词里夹着单个短横线，程序就无法确认是命令输入还是管道输入，先拒绝歧义。", d.Input)
	d.add("space", "只添加一个分隔空格", "joined", "task := strings.Join", "连接相邻的词时插入空格，不要再折叠词内原有空格。空词组交给管道分支处理。", fmt.Sprintf("候选 %q", value))
	d.add("check", "分开解释正文和启动项", "HEADLESS_STARTUP_SERVICE", "return task, strings.TrimSpace", "这里只缩小到正文。真实启动服务还要在交互终端检查缺失任务，并校验权限等选项。", result)
}

func (d *example) taskpipeExample(mode string) {
	task, input := "-", "库存\n"
	if mode == "direct" {
		task = "查库存"
	}
	if mode == "blank" {
		input = " \n"
	}
	d.Input = fmt.Sprintf("任务 %q，管道 %q", task, input)
	pipe := strings.NewReader(input)
	body, ok := learn.InputTask(task, pipe)
	result := fmt.Sprintf("%q", body)
	if !ok {
		result = "任务为空"
	}
	d.add("source", "终端还是管道", "stdinIsTty", "if task != \"-\"", "小实验约定短横线代表管道，命令行已有任务时直接交给后续流程，不去等输入关闭。", d.Input)
	d.add("read", "检查读者剩余字节", "readStdin", "raw, err := io.ReadAll", "用带游标的字符串读取器观察数据是否真的被消耗。直接任务不能提前耗尽管道。", fmt.Sprintf("剩余 %d 字节", pipe.Len()))
	d.add("keep", "正文原样交给模型", "task.trim", "return text, strings.TrimSpace", "清理首尾空白只用于判空。答案展示引号和换行转义，便于检查末尾是否丢了换行。", result)
}

func (d *example) policytextExample(mode string) {
	sandbox, approval := "workspace-write", "never"
	if mode == "read" {
		sandbox = "read-only"
	}
	if mode == "ask" {
		approval = "ask"
	}
	extra := []string{"/docs", "/docs"}
	d.Input = fmt.Sprintf("%s，追加 %v", sandbox, extra)
	line := learn.PolicyPreview(sandbox, approval, extra)
	d.add("policy", "先取预设再取覆盖值", "setApprovalPolicy", "parts := []string{mode}", "权限预设提供一对默认值，额外的审批开关只覆盖审批维度。先把两个维度拆开。", sandbox)
	d.add("roots", "筛选真正展示的目录", "renderPolicyContext", "if mode == \"workspace-write\"", "重复追加只保留第一次出现。只读会话不应提示有可用的额外写目录。", d.Input)
	d.add("explain", "补上当前审批说明", "NEVER_SENTENCE", "return strings.Join(parts", "这里显示的是政策说明的紧凑版。能否修改文件仍由工具在执行时根据有效策略决定。", line)
}

func (d *example) freshcontextExample(mode string) {
	old := learn.RunContext{Directory: "/shop", Sandbox: "workspace-write", Approval: "ask", Identity: "lead"}
	now := old
	if mode == "ask" {
		now.Approval = "never"
	}
	if mode == "child" {
		now.Identity = "worker"
	}
	d.Input = fmt.Sprint(old)
	decision := "沿用快照"
	if learn.NeedReminder(old, now) {
		decision = "发送替代快照"
	}
	d.add("history", "读取最后保留的上下文", "RuntimeContextProjection", "if before.Directory", "旧状态来自当前可见的历史。只保存曾经发给模型的说明，用它来比较新内容。", d.Input)
	d.add("compare", "比较组成说明的各个字段", "deepEqualJson", "if before.Sandbox", "把审批从询问切换到自动拒绝，目录值仍相同。比较目录字符串无法识别这种变化。", fmt.Sprint(now))
	d.add("refresh", "身份变化也算内容变化", "createUserMessage", "return before.Identity", "四项全部相同才复用旧提醒。原版比较分段数组，这里只取当前练习关心的四个字段。", decision)
}

func (d *example) grantrootExample(mode string) {
	name := "../docs/new.txt"
	if mode == "prefix" {
		name = "../docs-old/new.txt"
	}
	if mode == "jump" {
		name = "node/../../docs/new.txt"
	}
	d.Input = fmt.Sprintf("从 /shop 访问 %s", name)
	root, ok := learn.GrantedFile("/shop", name, []string{"/docs"})
	if !ok {
		root = "拒绝"
	}
	d.add("extra", "预先说明唯一授权", "additionalRoot", "if !path.IsAbs(cwd)", "练习假设工作目录与额外目录真实存在。实际授权前还需要检查是否物理目录。", d.Input)
	d.add("parent", "不允许绕过一个具名祖先", "writableRoots", "if part == \"..\" && named", "只有开头的父级可以用于选择相邻授权目录。有名字的组件可能是链接，不能先把它抵消掉。", fmt.Sprintf("额外根 %q", "/docs"))
	d.add("contain", "在目录边界处匹配", "checkedTarget", "strings.HasPrefix(absolute", "比较完整目录段。相似前缀的另一间仓库没有被授权，不能被第一个根顺带接纳。", root)
}

func (d *example) adoptExample(mode string) {
	cwd, role := "/shop", ""
	if mode == "foreign" {
		cwd = "/other"
	}
	if mode == "preset" {
		role = "review"
	}
	child := mode == "child"
	d.Input = fmt.Sprintf("原目录 /shop，当前 %s", cwd)
	status := learn.AdoptRun("/shop", cwd, role, child)
	d.add("identity", "先确认这是根会话", "assertAdoptable", "if child", "子任务由上级管理，直接运行可能跳过交付关系。这里把来源标志作为简化输入。", fmt.Sprintf("子会话 %t", child))
	d.add("origin", "读取原始目录", "observeSession", "if origin ==", "确认记录确实属于当前项目，也要能证明原始目录存在。不能用本次路径补上缺失证据。", d.Input)
	d.add("check", "在写入前核对预设", "presetForSession", "if preset !=", "未加载历史要求的预设就不能安全接管。真实运行器会在加锁以后再检查一次记录。", status)
}

func (d *example) runwindowExample(mode string) {
	events := []learn.RunFrame{{Seq: 2, Owner: "lead", Kind: "start"}, {Seq: 3, Owner: "lead", Kind: "old"}, {Seq: 4, Owner: "other", Kind: "start"}, {Seq: 5, Owner: "lead", Kind: "start"}, {Seq: 6, Owner: "lead", Kind: "answer"}}
	first := 4
	if mode == "old" {
		first = 2
	}
	if mode == "none" {
		first = 6
	}
	d.Input = fmt.Sprintf("目标 lead，起始序号 %d", first)
	seen := learn.RunWindow("lead", first, events)
	line := strings.Join(seen, " → ")
	if line == "" {
		line = "待开始"
	}
	d.add("offset", "先保存本轮分界", "firstSeq", "if e.Owner != id", "序号是单个会话的追加位置。只有会话身份和序号都符合，才可能成为本轮输出。", d.Input)
	d.add("start", "等待根回合开始", "summarize", "if e.Kind == \"start\"", "恢复时先来一条旧的结束记录并不代表新任务结束。没有看到新的开始就不要沿用它。", fmt.Sprintf("根任务事件数 %d", len(seen)))
	d.add("progress", "只交付本轮事件", "onSessionEvent", "return seen", "这段练习把两个过滤层合并展示。原版的结果折叠检查序号，机器行订阅检查会话对象。", line)
}

func (d *example) livedeltaExample(mode string) {
	chunks := []string{"", "查"}
	if mode != "inflight" {
		chunks = append(chunks, "库存")
	}
	if mode == "lf" {
		chunks = append(chunks, "\n")
	}
	d.Input = fmt.Sprintf("片段 %q", chunks)
	partial := learn.LiveNote(chunks, false)
	note := learn.LiveNote(chunks, mode != "inflight")
	d.add("open", "什么时候写标题", "streamReasoning", "if out.Len() == 0", "不要因为连接已经打开就先写进度标题，真正收到非空内容时才说明有一段新进度。", d.Input)
	d.add("delta", "每次只送新片段", "reasoning-delta", "out.WriteString(text)", "上游还未返回全部消息时，诊断通道已经能看到这些片段。空字符串不负责关闭当前进度。", fmt.Sprintf("已写入 %q", partial))
	d.add("close", "关闭前检查末尾", "close", "if done && out.Len()", "若最后一个片段已经带换行，不要额外制造空行。这里用引号明确显示末尾的控制字符。", fmt.Sprintf("%q", note))
}

func (d *example) callinputExample(mode string) {
	raw := "7"
	if mode == "none" {
		raw = ""
	}
	if mode == "overflow" {
		raw = "[1e400]"
	}
	if mode == "bad" {
		raw = "{"
	}
	d.Input = fmt.Sprintf("参数串 %q", raw)
	arg := learn.ToolArgument(raw)
	d.add("empty", "处理无参数特例", "parseArguments", "if raw == \"\"", "没有提供参数时显示空对象。JSON 的 null 是合法值，不能和空串用相同方式替换。", d.Input)
	d.add("decode", "解析完整 JSON 值", "nonFinite", "if err := json.Unmarshal", "超出浮点数可表示范围的值即使语法合法也不能可靠显示。解析失败时继续保留原始输入。", fmt.Sprintf("显示类型 %T", arg))
	d.add("call", "展示这次调用", "tool_call", "return value", "输出投影只负责呈现，不能因为参数能够解析就直接调用工具。工具层仍需独立验证权限和形状。", fmt.Sprintf("%T → %v", arg, arg))
}

func (d *example) answertextExample(mode string) {
	messages := [][]learn.VisibleBlock{{{Kind: "text", Text: "查询中"}}, {{Kind: "text", Text: "余"}, {Kind: "thinking", Text: "草稿"}, {Kind: "text", Text: "七件"}}, {{Kind: "tool", Text: "read"}}}
	if mode == "empty" {
		messages = append(messages[:1], messages[2])
	}
	if mode == "tool" {
		messages = messages[2:]
	}
	d.Input = fmt.Sprintf("本次收到 %d 条助手消息", len(messages))
	result := learn.VisibleAnswer(messages)
	if result == "" {
		result = "空答案"
	}
	d.add("select", "只抽取正文块", "extractTextContent", "if b.Kind == \"text\"", "同一条消息可以有正文、工具请求与其他进度。选取正文并按出现顺序拼接，不另加空格。", d.Input)
	d.add("retain", "只用非空正文替换", "outcome.text", "if text !=", "后面的消息可能只带工具调用，不能把上次已经得到的有效回答覆盖成一个空串。", fmt.Sprintf("最后消息块数 %d", len(messages[len(messages)-1])))
	d.add("result", "进度和终值分开", "thinking", "return answer", "诊断块可以出现在进度流里。最终回答只来自本次运行中最后一条含有可见文本的消息。", result)
}

func (d *example) retrytotalExample(mode string) {
	tries := [][]int{{1, 3}, {9}}
	if mode == "missing" {
		tries[0] = nil
	}
	if mode == "zero" {
		tries = [][]int{{0}}
	}
	d.Input = fmt.Sprintf("各次累计样本 %v", tries)
	n, ok := learn.AttemptTotal(tries)
	result := "省略用量"
	if ok {
		result = fmt.Sprintf("合计 %d", n)
	}
	d.add("sample", "同一次只取末值", "streamUsage", "total += samples", "流里面的中间值可能已经包含先前计数。第一行看到一和三时贡献三，不能贡献四。", d.Input)
	d.add("all", "检查每次是否都报告", "addUsage", "if len(samples) == 0", "缺少一次记录表示合计未知，明确回报零表示这次计数为零。这两种情况需要不同分支。", fmt.Sprintf("有完整样本 %t", ok))
	d.add("step", "按步骤独立结算", "stepUsage", "return total, len(attempts)", "在步骤结束才公布完整合计。下一步需要从空状态重新累计，不能带入本步的缺失标志。", result)
}

func (d *example) utf8budgetExample(mode string) {
	limit := 5
	if mode == "full" {
		limit = 6
	}
	if mode == "tiny" {
		limit = 2
	}
	d.Input = fmt.Sprintf("货架共 %d 字节，预算 %d", len("货架"), limit)
	v, cut := learn.TrimPreview("货架", limit)
	shown := v
	if v == "" {
		shown = "空前缀"
	}
	d.add("unit", "计量输入的实际字节", "MAX_STRING_BYTES", "if limit >= len(text)", "这里一个汉字占三个 UTF-8 字节。进度块按编码字节限制，最终答案另有一条输出路径。", d.Input)
	d.add("align", "检查切点是否为字符边界", "truncateUtf8", "utf8.RuneStart", "如果切点落在后续字节，就向前移动到这个字符的起始位置。输出前缀不能带半个汉字。", fmt.Sprintf("保留 %d 字节", len(v)))
	d.add("mark", "告诉外层是否发生裁剪", "boundValue", "return text[:limit], true", "原文完整时保留原样。任何一个字符串被裁剪，外层事件就必须标上截断标记。", func() string {
		if !cut {
			return v
		}
		return shown
	}())
}

func (d *example) boundtreeExample(mode string) {
	limit, depth := 3, 2
	if mode == "deep" {
		depth = 1
	}
	if mode == "ok" {
		limit = 6
	}
	tree := map[string]any{"货架": []any{"库存", 7}}
	d.Input = fmt.Sprint(tree)
	value := learn.PreviewTree(tree, limit, depth)
	d.add("keys", "键也是字符串", "boundKey", "out[cut(k)]", "对象有时把很长的名称放在键上。这里键和值采用相同的字节限制，原对象留给真正的处理者。", d.Input)
	d.add("depth", "容器消耗一层预算", "MAX_DEPTH", "if depth <= 0", "容器深度和字符串字节是不同限制。累计到允许的层数后，用标记代替更深的数组或对象。", fmt.Sprintf("展开 %d 层，字符串最多 %d 字节", depth, limit))
	d.add("copy", "保留值的原有类型", "Object.create", "return out", "按原始形状构造新的预览对象。未被裁剪的数字仍然是数字，不能为了显示方便把所有值都改成字符串。", fmt.Sprint(value))
}

func (d *example) linebudgetExample(mode string) {
	full, scalar, kind := `{"type":"x","step":1,"input":[7]}`, `{"type":"x","step":1}`, `{"type":"x"}`
	limit := len(full) + 1
	if mode == "scalar" {
		limit--
	}
	if mode == "kind" {
		limit = len(kind) + 1
	}
	d.Input = fmt.Sprintf("完整行连换行 %d，预算 %d", len(full)+1, limit)
	line := learn.LineBudget(full, scalar, kind, limit)
	stage := map[string]string{full: "完整行", scalar: "标量行", kind: "类型行"}[line]
	d.add("line", "为行尾留位置", "boundJsonLine", "if len(full)+1", "限制作用在整个传输帧上。刚好能装下 JSON 而放不下最后一个换行也要降级。", d.Input)
	d.add("scalar", "去掉嵌套输入", "scalars", "if len(scalars)+1", "只留顶层的数字和字符串等标量后重新编码，再判断这一行是否放得下。", fmt.Sprintf("标量行共 %d 字节", len(scalar)+1))
	d.add("kind", "留下最小事件", "bounded.type", "if len(kind)+1", "即使字段都很短，字段数量仍可能过多。最后只显示类型，运行时代码还会加截断标记。", stage)
}

func (d *example) runexitExample(mode string) {
	reason := "completed"
	if mode == "partial" {
		reason = "max-tokens"
	}
	if mode == "missing" {
		reason = ""
	}
	d.Input = fmt.Sprintf("停止原因 %q", reason)
	v, n := learn.RunExit("七件", reason)
	d.add("wait", "等任务树稳定", "waitForTreeWork", "line := answer", "先等根任务和子任务都完成，再取最后的可见回答。小实验从这个时刻给出的字符串开始。", d.Input)
	d.add("plain", "正文独立交付", "finish", "return line, 0", "即使最后一步无法完整执行也要保留已经生成的可见内容，不能用退出状态直接替换它。", fmt.Sprintf("标准输出 %q", v))
	d.add("exit", "按停止原因退出", "io.exit", "if reason == \"completed\"", "只有明确完成时才能让脚本进入成功分支，达到长度限制或没有终态都要返回失败。", fmt.Sprintf("退出 %d", n))
}

func (d *example) startupfailExample(mode string) {
	stage, code, machine := "argv", "flag", true
	if mode == "missing" {
		stage, code = "boot", "missing"
	}
	if mode == "other" {
		stage, code, machine = "boot", "detail", false
	}
	d.Input = fmt.Sprintf("阶段 %s，机器输出 %t", stage, machine)
	line := learn.StartupFailure(stage, code, machine)
	d.add("argv", "确认错误出现阶段", "boundJsonLine", "if stage == \"argv\"", "参数还没被接受时不应该写出虚假的会话头。机器模式只交付一个可以解析的错误行。", d.Input)
	d.add("clean", "先生成适合展示的消息", "fail", "switch code", "使用固定原因说明未知失败，避免把参数、环境变量或路径等细节混入终端记录。", fmt.Sprintf("已知类别 %t", code != "detail"))
	d.add("done", "检查通道和状态", "appExit", "return \"stdout + stderr \"", "启动后失败时需要明确告诉调用者任务失败。机器输出和终端诊断可以同时存在，不能重复启动。", line)
}
