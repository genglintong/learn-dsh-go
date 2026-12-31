package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/learn"
)

func (d *example) titleExample(mode string) error {
	modes := map[string][]string{
		"firstprompt": {"human", "pinned", "notice", "zero"},
		"shorttitle":  {"short", "space", "tiny", "words"},
		"titleframe":  {"exact", "over", "raw", "quoted"},
		"titleanswer": {"plain", "inside", "tool", "partial", "blank"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown title mode")
	}
	switch d.Sample {
	case "firstprompt":
		d.firstpromptExample(mode)
	case "shorttitle":
		d.shorttitleExample(mode)
	case "titleframe":
		d.titleframeExample(mode)
	case "titleanswer":
		d.titleanswerExample(mode)
	}
	return nil
}

func (d *example) firstpromptExample(mode string) {
	events := []learn.PromptEvent{{Seq: 0, Source: "working-directory", Text: "cwd"}, {Seq: 2, Source: "user", Text: " "}, {Seq: 5, Source: "user", Text: "铅笔 七元"}, {Seq: 8, Source: "user", Text: "尺子"}}
	pinned := mode == "pinned"
	if mode == "notice" {
		events = events[:2]
	}
	if mode == "zero" {
		events = []learn.PromptEvent{{Seq: 0, Source: "user", Text: "铅笔"}}
	}
	d.Input = fmt.Sprintf("已命名 %t · 候选 %v", pinned, events)
	d.add("existing", "先查原来的标题", "onUserMessage", "if hasTitle", "历史已经有题目时跳过自动命名。恢复会话时先折叠旧事件，防止第一次开口把旧标题顶掉。", fmt.Sprintf("已有标题 %t", pinned))
	d.add("origin", "分辨来源", "sessionTitleUserMessageOf", `event.Source != "user"`, "工作目录提示也用用户角色发给模型。只有来源标签能帮我们找出读者真正输入的内容。", fmt.Sprintf("首项来源 %s", events[0].Source))
	result := "保持原状"
	if seq := learn.PickPrompt(events, pinned); seq >= 0 {
		result = fmt.Sprintf("seq %d", seq)
	}
	d.add("first", "取最早有效序号", "ensureFallback", "strings.TrimSpace(event.Text)", "折叠输入时先跳过纯空白。返回值小于零才表示没找到，原生日志的第一项序号就是零。", result)
}
func (d *example) shorttitleExample(mode string) {
	words, limit := 3, 12
	switch mode {
	case "space":
		limit = 7
	case "tiny":
		limit = 1
	case "words":
		words, limit = 2, 40
	}
	text := " 铅笔\t七元\n报价 "
	parts := strings.Fields(text)
	d.Input = fmt.Sprintf("输入 %q · 最多 %d 词和 %d 字节", text, words, limit)
	d.add("fields", "先收起多余空白", "cleanTitleText", "strings.Fields(text)", "把换行和制表符收成词界。原版还会先剥掉终端转义和影响显示方向的控制符。", fmt.Sprint(parts))
	joined := strings.Join(parts[:min(len(parts), words)], " ")
	d.add("words", "用空格重新连接", "fallbackSessionTitle", "joined := strings.Join", "一个空格也占一个字节。中文按空白分词，在这一层不能把每个汉字直接算成一个词。", fmt.Sprintf("%s · %d 字节", joined, len(joined)))
	result := learn.ShortTitle(text, words, limit)
	if result == "" {
		result = "留空"
	}
	d.add("bytes", "只交付完整字符", "truncateTitleUtf8", "if end+n > limit", "下一字会超限就停下来，再去掉末尾的空格。即使首字放不下，也不能交出半个字符。", result)
}
func (d *example) titleframeExample(mode string) {
	text := "铅笔"
	if mode == "quoted" {
		text = "铅笔\n\"价格\" <&>"
	}
	full, _ := learn.FrameTitle(5, text, 4096)
	limit := len(full)
	if mode == "over" {
		limit--
	}
	if mode == "raw" {
		limit = len(text)
	}
	d.Input = fmt.Sprintf("首条 %q · 预算 %d 字节", text, limit)
	d.add("one", "固定一条人类消息", "onMainRequest", "func FrameTitle", "记录主请求的模型后，标题服务才知道该交给谁。这里只传原生序号和人类原文，省去目录与工具结果。", fmt.Sprintf("seq 5 · 原文 %d 字节", len(text)))
	d.add("json", "将原文放入数组", "frameMessages", "enc.Encode", "正文中的引号和换行必须经过 JSON 编码。把数组按字节裁断，会让接收者看到没有闭合的结构。", full)
	result := "整次放弃"
	if _, ok := learn.FrameTitle(5, text, limit); ok {
		result = "完整发送"
	}
	d.add("budget", "比较完整输入和上限", "executeSessionTitleLlm", "if len(frame) > limit", fmt.Sprintf("完整输入有 %d 字节，预算是 %d 字节。这里展示决策，练习不连接网络。", len(full), limit), result)
}
func (d *example) titleanswerExample(mode string) {
	output := "\n **铅笔报价** \n解释"
	finish := "stop"
	switch mode {
	case "inside":
		output = "**甲** 和 **乙**"
	case "partial":
		finish = "max-tokens"
	case "blank":
		output = "\n  "
	}
	tool := mode == "tool"
	d.Input = fmt.Sprintf("本地已有原题 · %q", output)
	d.add("finish", "先检查结束原因", "titleFromResponse", `finish != "stop"`, "标题调用没有工具权限。响应只要截断或夹带调用就作废，不能拿它的文字覆盖已保存的标题。", fmt.Sprintf("%s · 工具 %t", finish, tool))
	d.add("line", "只取第一行有效文字", "titleFromOutput", "line := strings.TrimSpace", "正常回答才进入这一步。空行可以跳过，解释行不要拼进来，分开的两组强调也不能一刀去掉首尾。", "首行判定 · 只拆整行包裹")
	result := learn.AcceptCaption("原题", finish, output, tool)
	d.add("commit", "保留旧题或接受新题", "validateResult", "return inner", "练习用返回值表达接受与否。运行时还会检查请求是否失效、输入序号是否属于这次请求，再追加标题。", result)
}
