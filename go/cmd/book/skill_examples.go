package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/internal/skills"
	"dsh-lesson/learn"
)

// This panel accepts only the named in-memory variations below. It never
// discovers skills in the reader's workspace or executes their contents.
func (d *example) skillExample(mode string) error {
	modes := map[string][]string{
		"front":     {"valid", "manual", "invalid", "open"},
		"winner":    {"guarded", "absent", "tie", "missing"},
		"gesture":   {"all", "hook", "partial", "repeat"},
		"lookup":    {"rename", "disabled", "before", "fresh"},
		"catalogue": {"retire", "first", "incomplete", "compact", "same"},
		"rescan":    {"blocked", "failed", "resource", "normal"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown skill mode")
	}
	switch d.Sample {
	case "front":
		d.frontExample(mode)
	case "winner":
		d.winnerExample(mode)
	case "gesture":
		d.gestureExample(mode)
	case "lookup":
		d.lookupExample(mode)
	case "catalogue":
		d.catalogueExample(mode)
	case "rescan":
		d.rescanExample(mode)
	}
	return nil
}

func (d *example) frontExample(mode string) {
	bit := map[string]string{"valid": "no", "manual": "yes", "invalid": "maybe", "open": "no"}[mode]
	raw := "---\r\nname: price\r\ndescription: 'A --- B'\r\ndisable-model-invocation: " + bit + "\r\n"
	if mode != "open" {
		raw += "---\r\n按分计算\r\n---\r\n最后换算"
	}
	d.Input = raw
	header, body, split := learn.SplitSkillHeader(raw)
	d.add("start", "只检查文件的首行", "parseFrontmatter", "open, tail, found", "去掉行尾的回车再比较。开头的三个横线必须独占一行。", "首行完整 · CRLF")
	d.add("scan", "跳过描述里的三横线", "findClosingFrontmatter", "line, next, more", "描述中的三横线不是完整的一行，继续移动游标。遇到完整分隔行才停止。", "description · A --- B")
	if !split {
		d.add("skip", "到末尾还没有闭合", "findClosingFrontmatter", "if !more", "不能把不完整的输入交给解码器。也没有可以单独发送的正文。", "跳过 · 缺少闭合行")
		return
	}
	d.add("cut", "按偏移切两段", "parseSkillFile", "return tail[:len(tail)-len(rest)]", "头部用来解码，正文内部的换行和横线保留。此处还没有把正文送给模型。", fmt.Sprintf("头部 %d 字节 · 正文 %d 字节", len(header), len(body)))
	doc, ok := skills.Parse(raw)
	d.add("parse", "解码禁止模型的字段", "frontmatterBoolean", "func SplitSkillHeader", "基础函数只切分。这里继续调用实际的 Go 解析器，未知值不能当成缺省。", "disable-model-invocation = "+bit)
	result := "跳过 · 权限字段无效"
	if ok {
		if doc.Model {
			result = doc.Name + " · 允许用户和模型"
		} else if doc.User {
			result = doc.Name + " · 仅用户可调用"
		}
	}
	d.add("policy", "把禁止转换成正向许可", "parseInvocationPolicy", "func SplitSkillHeader", "将否定方向的字段取反。用户入口使用自己的开关，缺省时可以点名。", result)
}
func (d *example) winnerExample(mode string) {
	docs := []learn.SkillSummary{{Name: "price", From: "home", Rank: 400, Model: true}}
	if mode != "absent" {
		docs = append(docs, learn.SkillSummary{Name: "price", From: "project", Rank: 100, Model: mode != "guarded"})
	}
	if mode == "tie" {
		docs = append(docs, learn.SkillSummary{Name: "price", From: "second", Rank: 100, Model: true})
	}
	name := "price"
	if mode == "missing" {
		name = "tax"
	}
	d.Input = "skill(" + name + ")"
	d.add("roots", "逐个收集来源", "roots", "for _, doc := range docs", "基础题把输入顺序打乱，迫使我们显式比较优先级。真实 Go 目录按优先级进入。", fmt.Sprintf("候选 %d 份", len(docs)))
	for i, entry := range docs {
		best, _ := learn.PickSkill(docs[:i+1], name)
		selected := best.From
		if selected == "" {
			selected = "无匹配"
		}
		d.add("pick", "按名字和优先级选", "compareIndexedCandidates", "doc.Rank < best.Rank", "只处理查询的名字，数字越小越靠前。相同数字保留已有候选。", fmt.Sprintf("%s · %d → %s", entry.From, entry.Rank, selected))
	}
	best, code := learn.PickSkill(docs, name)
	d.add("dedup", "同名只留一个", "collectLayer", "if doc.Name != name", "这一步结束以后才判断哪一方可以使用。更宽松的副本没有第二次参选机会。", fmt.Sprintf("命中 %t · 模型允许 %t", best.Name != "", best.Model))
	if code == "" {
		code = "允许模型"
	}
	if best.Name != "" {
		code = best.From + " · " + code
	}
	d.add("policy", "检查实际胜者", "isModelInvocable", "case !best.Model", "原版先取摘要再校验。没有这个名字、存在但不许模型用，是两种不同的返回。", code)
}
func (d *example) gestureExample(mode string) {
	hook := learn.SkillInput{Source: "hooks-claude-code", Blocks: []string{"/build"}}
	user := learn.SkillInput{Source: "user", Blocks: []string{"检查 /price /price /tax.", "/tax"}}
	if mode == "repeat" {
		user.Blocks = []string{"/price", "/price /price"}
	}
	if mode == "partial" {
		user.Blocks = []string{"/", "price"}
	}
	batch := []learn.SkillInput{hook}
	if mode != "hook" {
		batch = append(batch, user)
	}
	d.Input = "钩子提示 /build"
	if len(batch) > 1 {
		d.Input += " · 用户 " + strings.Join(user.Blocks, " | ")
	}
	d.add("accepted", "只看本步接受的输入", "agent/pre-step", "for _, m := range batch", "只处理这一步已经接受的输入。既不扫描旧会话，也不搜索整个请求字符串。", fmt.Sprintf("%d 条输入", len(batch)))
	d.add("source", "先排除钩子提示", "invokedSkillNames", "if m.Source !=", "角色都是 user，来源仍然不同。这里的 /build 不能代替用户发起调用。", fmt.Sprintf("用户消息 %d 条", len(batch)-1))
	names := learn.GestureNames(batch)
	if len(batch) > 1 {
		d.add("words", "每块按空白切词", "SKILL_GESTURE", "slashSkill.FindStringSubmatch", "斜线前后需要有明确边界。跨块拼出的词、末尾带句号的词都不成立。", fmt.Sprintf("输入块 %d 个", len(user.Blocks)))
	}
	result := "没有用户点名"
	if len(names) > 0 {
		result = strings.Join(names, " → ")
	}
	d.add("names", "保留第一次出现的顺序", "invokedSkillNames", "return order", "局部去重表只活一批。下一步用户再次点名时，可以再次展开正文。", result)
}
func (d *example) lookupExample(mode string) {
	index := learn.SkillSummary{Name: "price", From: "p.md", Rank: 100, Model: mode != "before"}
	doc := learn.SkillFile{Name: "price", Body: "新正文", Model: mode != "disabled"}
	if mode == "rename" {
		doc.Name = "tax"
	}
	d.Input = fmt.Sprintf("目录 price · 文件 %s", doc.Name)
	d.add("policy", "先看目录中是否允许", "isModelInvocable", "if !index.Model", "已被禁用的名字无需重读正文。工具只在本次目录允许的范围内继续。", fmt.Sprintf("Model = %t", index.Model))
	reads, forgot := 0, 0
	body, code := learn.LookupSkill(index, func(path string) (learn.SkillFile, bool) {
		reads++
		d.add("open", "回到同一个位置", "provider.get", "doc, ok := read", "索引保存的是所在位置。文件可能在目录送出后发生变化，正文必须来自当前版本。", path)
		d.add("read", "核对现在的名字与权限", "parseSkillFile", "if doc.Name != index.Name", "从文件重新得到名字与模型权限。名字变化要撤下旧索引，收紧权限则立即拒绝。", fmt.Sprintf("name = %s · Model = %t", doc.Name, doc.Model))
		return doc, true
	}, func(path string) {
		forgot++
		d.add("forget", "这次拒绝，下次重查", "invalidateEntry", "forget(index.From)", "旧名字不可以读新正文。让下一次快照找到新名字，当前调用保持失败。", path+" · 索引失效")
	})
	d.add("reads", "核对实际的读取次数", "isModelInvocable", "func LookupSkill", "这一计数来自回调。初始策略已经拒绝和重读后才拒绝会得到不同的次数。", fmt.Sprintf("读取 %d 次", reads))
	result, ref, anchor := body, "renderSkillContent", "return doc.Body"
	if code != "" {
		result, ref, anchor = code, "isModelInvocable", "func LookupSkill"
	}
	if forgot > 0 {
		result += fmt.Sprintf(" · 失效 %d 次", forgot)
	} else {
		result += fmt.Sprintf(" · 读取 %d 次", reads)
	}
	d.add("result", "只交付本次获准的正文", ref, anchor, "成功时进阶版本会添加资源基目录。失败时模型得到错误码和提示，正文没有交付。", result)
}
func (d *example) catalogueExample(mode string) {
	current := learn.SkillList{Rows: [][2]string{{"price", "计价"}}}
	next := learn.SkillList{}
	visible := &current
	published := mode != "first" && mode != "incomplete"
	if mode == "compact" || !published {
		visible = nil
	}
	if mode == "compact" || mode == "same" {
		next = current
	}
	if mode == "incomplete" {
		next.Incomplete = true
	}
	d.Input = "历史与当前快照"
	d.add("ever", "有没有发布过", "catalogHistory", "if published", "会话历史表明是否发过目录。压缩可以隐藏早先事件，但不会抹掉发布事实。", fmt.Sprintf("published = %t", published))
	d.add("visible", "当前看不看得见", "catalogHistory", "if visible != nil", "可见且内容相同时才可以跳过。没有可见目录和可见的空目录不同。", fmt.Sprintf("有可见清单 %t", visible != nil))
	d.add("digest", "条目和完整性一起比较", "digestCatalogEntries", "visible.Incomplete == next.Incomplete", "一次扫描没有确认任何技能时，目录可能是真空，也可能仅仅是某个来源未能返回。", fmt.Sprintf("条目 %d · 完整 %t", len(next.Rows), !next.Incomplete))
	action := learn.PublishSkills(published, visible, next)
	result, ref := "空目录", "renderCatalogUpdate"
	if len(next.Rows) > 0 {
		result = next.Rows[0][0]
	}
	if next.Incomplete {
		result, ref = "发现未完成", "renderCatalogMessage"
	}
	if action == "skip" {
		result, ref = "无需发消息", "renderCatalogMessage"
	}
	d.add("emit", "决定是否发送", ref, "func PublishSkills", "如果发过，清单变化时要完整替换。第一次扫描完整且为空则无需提醒。", action+" · "+result)
}
func (d *example) rescanExample(mode string) {
	w := learn.SkillWrite{Root: "/repo/.dsh/skills", Path: "/repo/.dsh/skills/price/SKILL.md", Committed: mode != "failed", ReceiptOK: mode == "normal" || mode == "resource"}
	if mode == "resource" {
		w.Path = "/repo/.dsh/skills/price/rules.md"
	}
	d.Input = "write · " + w.Path
	d.add("publish", "先核对实际写入", "fs/observed", "if !w.Committed", "观察的是文件发布的时刻。写入没有发生，后面的检查就不能凭空制造新文件。", fmt.Sprintf("文件已写成 %t", w.Committed))
	d.add("receipt", "再看模型回执", "mutationToolName", "Committed, ReceiptOK bool", "后置钩子可以拦住回执。写入事实与模型收到的结果在这里可能不同。", fmt.Sprintf("回执成功 %t", w.ReceiptOK))
	if w.Committed {
		d.add("path", "只关心两类相对路径", "isPotentialSkillPath", "parts := strings.Split", "根目录的 Markdown 或下一层的 SKILL.md 才会让索引变化。附加资料不在候选集合里。", strings.TrimPrefix(w.Path, w.Root+"/"))
	}
	result := "保持缓存 · 没有写入"
	if learn.RescanSkills(w) {
		result = "重新扫描 · 清单有 price"
	} else if w.Committed {
		result = "保持缓存 · 只改资料"
	}
	d.add("decide", "等下一次请求重查", "observeHostMutation", "func RescanSkills", "这里判定是否需要重查。完整实验还要在下一次步骤组装时对比新旧目录。", result)
}
