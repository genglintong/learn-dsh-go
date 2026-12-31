package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) powerShellExample(mode string) error {
	modes := map[string][]string{
		"shellscope":  {"keep", "fresh"},
		"shellenv":    {"inherit", "empty"},
		"readyproof":  {"early", "send", "echo", "child", "ready"},
		"shellquote":  {"variable", "multi", "literal", "double"},
		"shellfooter": {"echo", "split", "pass", "fail"},
		"shellresult": {"clip", "fail", "time"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown powerShell mode")
	}
	switch d.Sample {
	case "shellscope":
		d.shellscopeExample(mode)
	case "shellenv":
		d.shellenvExample(mode)
	case "readyproof":
		d.readyproofExample(mode)
	case "shellquote":
		d.shellquoteExample(mode)
	case "shellfooter":
		d.shellfooterExample(mode)
	case "shellresult":
		d.shellresultExample(mode)
	}
	return nil
}

func (d *example) shellscopeExample(mode string) {
	body := "Write-Output 'two words'"
	reuse := mode == "keep"
	args := learn.ChoosePowerShell(reuse, body)
	d.Input = body
	route := "后续写入"
	if slices.Contains(args, body) {
		route = "最后一项是脚本"
	}
	d.add("resolve", "先确定启动谁", "resolvePwshPath", "args := []string", "两条路径都使用无配置文件的 PowerShell。指定可执行文件由配置层负责，练习只构造参数。", strings.Join(args[:2], " "))
	d.add("owner", "判断谁保管上一次状态", "persistentShells", "if reuse", "上次赋值保存在那一个进程的内存里。只有沿用同一个进程，下一次才有机会读回来。", fmt.Sprintf("复用终端 %t", reuse))
	d.add("startup", "区分启动程序和发送脚本", "resolveConfig", "return args", "交互式启动之后还要等待真正的提示符。独立进程则在创建时就有了整个脚本。", strings.Join(args, "  |  "))
	d.add("send", "数清操作系统收到几个参数", "argv", "return append(args", "两处空格都属于脚本正文。把每个词拆成单独参数会改变解释器收到的程序。", fmt.Sprintf("%d 项 · %s", len(args), route))
}

func (d *example) shellenvExample(mode string) {
	env := map[string]string{}
	if mode == "inherit" {
		env = map[string]string{"PS1": "old", "NO_COLOR": "0", "LANG": "C", "PROMPT_COMMAND": "old"}
	}
	d.Input = fmt.Sprintf("从 %d 个已过滤的键开始", len(env))
	next := learn.PowerEnv(env)
	prompt := "已移除"
	if _, ok := next["PS1"]; ok {
		prompt = "存在"
	}
	lang := next["LANG"]
	if lang == "" {
		lang = "未提供"
	}
	d.add("copy", "建立独立的环境副本", "spawnSpec", "next := make", "原环境属于宿主，命令自己的默认值不应写回。原版在构造启动请求时也会得到一份独立对象。", fmt.Sprintf("父进程 %d 项", len(env)))
	d.add("prompt", "去掉旧提示符机制", "PWSH_PROMPT_SETUP", "key == \"PS1\"", "PowerShell 会通过函数发出受控标记。保留旧终端的提示符不等于安装了这个函数。", "PS1 "+prompt)
	d.add("color", "让最后一层控制颜色", "childEnvironment", "next[\"NO_COLOR\"]", "先继承仍有用的语言设置，最后固定颜色开关。顺序反过来会让父进程重新覆盖这个约定。", fmt.Sprintf("PS1 %s · NO_COLOR %s · LANG %s", prompt, next["NO_COLOR"], lang))
}

func (d *example) readyproofExample(mode string) {
	e := learn.PowerEvidence{NativePrompt: true, Raw: mode != "early", Quiet: true}
	e.Sent = mode != "early" && mode != "send"
	e.Marked = mode == "child" || mode == "ready"
	e.Complete = true
	e.Owner = mode == "ready"
	d.Input = fmt.Sprintf("已发送 %t · 屏幕已出现提示符", e.Sent)
	decision := learn.PowerInput(e)
	d.add("type", "先判断输入行会怎样传递", "startupSession", "if !e.Sent", "在这台机器上，默认提示符可能早于行编辑器出现。课程在提交初始化脚本前多查一步回车转换。", fmt.Sprintf("行编辑器已接管 %t", e.Raw))
	d.add("once", "区分首发和继续观察", "startSend", "e.NativePrompt && e.Raw", "首发负责写入初始化脚本。脚本已经发送后，继续等待不应让它被执行第二遍。", fmt.Sprintf("已经发送 %t", e.Sent))
	d.add("proof", "不要把回显当成控制信号", "pollReadiness", "if e.Marked", "可见字符能被任意程序打印。这里要求控制标记、完整尾部、前台所有权和足够静默同时成立。", fmt.Sprintf("标记 %t · 属于当前 shell %t", e.Marked, e.Owner))
	d.add("deadline", "同一个启动时限内决定下一步", "startupTimeout", "return \"ready\"", "等待意味着继续观察剩余时间，不能重置总时钟。只有得到完整证据才可以交出第一条用户命令。", decision)
}

func (d *example) shellquoteExample(mode string) {
	body := map[string]string{"variable": "$price", "multi": "a\nb", "literal": "a`nb", "double": "\"ok\""}[mode]
	d.Input = fmt.Sprintf("脚本 %q", body)
	quoted := learn.QuotePowerScript(body)
	d.add("outer", "数清楚有几层字符串", "wrapCommand", "var buf", "脚本会先进入外层双引号字符串，之后才交给解释器。变量解析应该发生在内层。", fmt.Sprintf("输入 %d 个字符", len([]rune(body))))
	d.add("escape", "对每个原字符只处理一次", "quoteForPwsh", "switch ch", "真实换行编码后只有一个转义前缀，原来就写在输入里的反引号会变成两个。", fmt.Sprintf("编码后 %d 个字符", len([]rune(quoted))))
	d.add("submit", "把一整行交给首次发送", "startSend", "return string(buf)", "外层解码之后得到原脚本。物理输入中的唯一一次提交由终端负责，脚本编码函数不负责提交。", quoted)
}

func (d *example) shellfooterExample(mode string) {
	line := map[string]string{"echo": "' + $__s)\n", "split": "2", "pass": "0\n", "fail": "23   \n"}[mode]
	d.Input = fmt.Sprintf("结束标记后的片段 %q", line)
	status, ok := learn.ReadPowerFooter(line)
	result := "尚无结果"
	if ok {
		result = fmt.Sprintf("收到状态 %d", status)
	}
	d.add("match", "选定本次的最后一个标记", "markers", "n, digits :=", "上一条命令的标记不会被复用。练习省略随机后缀，直接从候选结束标记之后开始。", d.Input)
	d.add("parse", "把数字和行尾分开", "commandOutput", "case ch == '\\n'", "最后一个数字后面还可能跟着更多数字。读到换行，才能知道本次状态字段已经完整。", fmt.Sprintf("包含换行 %t", strings.Contains(line, "\n")))
	d.add("wait", "有后续页就继续读取", "retainedScrollback", "case ch == ' '", "数字后允许终端用空格补齐。若只有半行，等待后续输出时仍要沿用同一条命令。", fmt.Sprintf("完整状态 %t", ok))
	d.add("status", "把没有结果和成功区分开", "partialOutput", "return n, digits > 0", "数值零是合法的成功状态。无结果时布尔位为假，不能据此宣告成功或自动重跑。", result)
}

func (d *example) shellresultExample(mode string) {
	body, exit := "A🍎Z", 0
	if mode == "clip" {
		body = "AAA🍎Z"
	}
	if mode == "fail" {
		exit = 4
	}
	d.Input = body + " · 额度 4"
	result, discard := learn.PowerOutput(body, 4, exit, mode == "time")
	next := "沿用"
	if discard {
		next = "重开"
	}
	d.add("budget", "为表情留两个单元", "maybeTruncate", "if ch > 0xffff", "在 Go 中一个表情可能只占一次迭代，在协议里却要占两个 UTF-16 单元。预算必须统一。", fmt.Sprintf("%d 个字符 · 4 个单元额度", len([]rune(body))))
	d.add("clip", "只裁剪正文", "renderCaptured", "if units > limit", "先算正文边界，再追加失败标志。否则当正文占满额度，读者就再也看不见错误原因。", result)
	d.add("reset", "先判断终端本身还在不在", "respondToSessionExit", "if exit != 0", "独立程序退出和整个终端退出有不同后果。练习中的非零状态只属于程序，终端仍然可以复用。", fmt.Sprintf("程序状态 %d", exit))
	d.add("next", "决定下一次沿用还是新开", "timeoutOf", "if timedOut", "超时后工作目录和变量已经不再可信，下一次要从工作区重新开一个终端。", result+" · "+next)
}
