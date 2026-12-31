package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dsh-lesson/internal/instructions"
	"dsh-lesson/learn"
)

// Inputs are closed sets of in-memory scenarios. An HTTP request can select a
// variation, never a directory, file or command on the machine running the book.
func (d *example) instructionExample(mode string) error {
	modes := map[string][]string{
		"roots":    {"inner", "outer", "none", "error"},
		"siblings": {"same", "independent", "reserved"},
		"budget":   {"split", "ten", "eleven", "tiny"},
		"touched":  {"read", "failed", "patch", "outside"},
		"refresh":  {"wait", "remove", "new", "same"},
		"visible":  {"resume", "changed", "move", "compact"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown instruction mode")
	}
	switch d.Sample {
	case "roots":
		d.rootExample(mode)
	case "siblings":
		d.siblingExample(mode)
	case "budget":
		d.budgetExample(mode)
	case "touched":
		d.touchExample(mode)
	case "refresh":
		d.refreshExample(mode)
	case "visible":
		d.visibleExample(mode)
	}
	return nil
}

func (d *example) rootExample(mode string) {
	d.Input = "/repo/ui/src · 查找 .git"
	dirs, err := learn.InstructionDirs("/repo/ui/src", func(marker string) (bool, error) {
		found := mode == "inner" && marker == "/repo/ui/.git" || mode == "outer" && marker == "/repo/.git"
		failure := mode == "error" && marker == "/repo/ui/.git"
		result := "未找到"
		if found {
			result = "命中，停止上行"
		}
		if failure {
			result = "检查失败"
		}
		d.add("check", "问一层目录", "findProjectRoot", "found, err := hasMarker", "普通文件和目录标记都算命中。暂时不要读取说明正文。", marker+" · "+result)
		if failure {
			return false, errors.New("lookup failed")
		}
		return found, nil
	})
	if err != nil {
		d.add("fail", "停止准备", "findProjectRoot", "if err != nil", "无法判断根的位置时，继续向外读可能引入不属于本项目的说明。", "查找失败 · 不读说明")
		return
	}
	d.add("reverse", "从根开始阅读", "ancestorChain", "return out, nil", "查找向上，采用向下。没有标记时只有当前目录。", strings.Join(dirs, " → "))
}

func (d *example) siblingExample(mode string) {
	d.Input = "三份文件 · 都写着 run"
	docs := []learn.GuideFile{{Dir: "user-global", Name: "AGENTS.md", Body: "run"}, {Dir: "agents-global", Name: "AGENTS.md", Body: " run "}, {Dir: "ui", Name: "AGENTS.md", Body: "run"}}
	if mode == "independent" {
		docs[1].Body = "test"
		d.Input = "第二份改为 test"
	}
	if mode == "reserved" {
		docs[2].Dir = "./user-global"
		d.Input = "项目里有同名目录"
	}
	for i, doc := range docs {
		kept := learn.GuideFiles(docs[:i+1])
		action := "重复，略去"
		if kept[len(kept)-1] == doc {
			action = "保留原文"
		}
		ref := []string{"trimmedInstructionDigest", "instructionCandidateGroup", "escapeProjectDisplayPath"}[i]
		anchor := []string{"strings.TrimSpace", "group =", "group := doc.Dir"}[i]
		d.add("dedup", fmt.Sprintf("检查第 %d 份", i+1), ref, anchor, "比较键可以忽略首尾空白，交付正文仍然保留原始字节。", doc.Dir+" · "+action)
	}
	var dirs []string
	for _, doc := range learn.GuideFiles(docs) {
		dirs = append(dirs, doc.Dir)
	}
	d.add("kept", "按发现顺序交付", "dedupInstructionFilesByCandidateGroup", "return kept", "同一目录里的重复才会被省略。两个全局位置共享比较集合。", strings.Join(dirs, " · "))
}

func (d *example) budgetExample(mode string) {
	if mode == "split" {
		d.Input = "全局 180 字节 · 项目 base 与 151 个甲 · 每组 425"
		const global = "$DSH_HOME/AGENTS.md"
		files := []instructions.Section{{Directory: instructions.User, Path: global, Text: strings.Repeat("g", 180)},
			{Directory: ".", Path: "AGENTS.md", Text: "base"}, {Directory: ".", Path: "CLAUDE.md", Text: strings.Repeat("甲", 151)}}
		home, repo, both := instructions.Preview(files[:1], 425), instructions.Preview(files[1:], 425), instructions.Preview(files, 425)
		d.add("read", "先验单份源文件", "readBounded", "func FitRule(", "读入上限为 500。检查字节数，再进入课程里的试装函数。", fmt.Sprintf("%d 字节 · 可读", len(files[2].Text)))
		d.add("global", "全局单算", "markerText", "len(frame(prefix))", "下面两个试装和最后一次合并都调用实际 Go 渲染器。标记和路径也占预算。", fmt.Sprintf("正文 %d · 整段 %d", home.Retained[global], home.Size))
		d.add("project", "项目单算", "truncateUtf8", "utf8.RuneStart", "保留最具体的文件，空余字节不足时不拆分汉字。", fmt.Sprintf("正文 %d · 整段 %d", repo.Retained["CLAUDE.md"], repo.Size))
		d.add("join", "合并共享外框", "renderInstructionChains", "return best, true", "练习负责一段，原版再合并两组。最终长度由同一个 Go 运行时计算。", fmt.Sprintf("%d + %d 字节正文 · 总计 %d", both.Retained[global], both.Retained["CLAUDE.md"], both.Size))
		return
	}
	limit := map[string]int{"ten": 10, "eleven": 11, "tiny": 2}[mode]
	d.Input = fmt.Sprintf("甲a😀乙 · 预算 %d", limit)
	frame := func(s string) string { return fmt.Sprintf("[%d]%s", len(s), s) }
	d.add("bytes", "测完整输入", "markerText", "func FitRule(", "先看长度标签。它也是请求内容。", fmt.Sprintf("%d 字节", len(frame("甲a😀乙"))))
	best, ok := learn.FitRule("甲a😀乙", limit, func(s string) string {
		full := frame(s)
		d.add("try", "试装一段", "truncateToFit", "len(frame(prefix))", "每次退到合法 UTF-8 边界再计算外框，不能只算字数。", fmt.Sprintf("%s · %d / %d", full, len(full), limit))
		return full
	})
	result := "连空框也放不下"
	if ok {
		result = fmt.Sprintf("%s · %d 字节", frame(best), len(frame(best)))
	}
	d.add("prefix", "保留最长有效前缀", "truncateUtf8", "return best, true", "预算 10 和 11 相邻，却决定了能不能放下整个 emoji。", result)
}

func (d *example) touchExample(mode string) {
	use := learn.FileUse{Tool: "read", Path: "lib/db/price.go", Failed: mode == "failed"}
	if mode == "patch" {
		use.Tool = "apply_patch"
	}
	if mode == "outside" {
		use.Path = "../other/price.go"
	}
	d.Input = use.Tool + " · " + use.Path
	calls := []learn.FileUse{use}
	d.add("request", "步骤还没结束", "projectTouch", "for _, call := range calls", "先拿到工具结果，不能因模型写出一个路径就去取说明。", use.Tool+" · "+use.Path)
	dirs := learn.BelowCWD("/repo", calls)
	result := "不产生候选目录"
	if len(dirs) > 0 {
		result = strings.Join(dirs, " → ")
	}
	d.add("result", "筛选结果和路径", "tools/result", "if call.Failed", "只有成功且未取消的 read、write、edit 才有机会进入路径检查。", result)
	d.add("dirs", "列出后代", "descendantDirsBetween", "filepath.Rel", "从当前目录到目标的父目录，略过当前层和已经出现的位置。", fmt.Sprintf("检查 %d 层", len(dirs)))
	final := "没有新说明"
	if len(dirs) > 0 {
		final = "下一步 · " + strings.Join(dirs, " + ")
	}
	d.add("deliver", "准备下一步", "syncInbox", "return out", "假设每个候选目录各有一份新说明。运行时检查正文后才把变化合在一条消息里。", final)
}

func (d *example) refreshExample(mode string) {
	d.Input = "同一目录里 A、B 进入下一轮检查"
	docs := []learn.RuleProbe{{Slot: "A", Old: "v1", Current: "v2"}, {Slot: "B", Old: "v1", Unavailable: mode == "wait"}}
	if mode == "new" {
		docs[1].Old = ""
		docs[1].Current = "v3"
	}
	if mode == "same" {
		docs[0].Current = "v1"
		docs[1].Current = "v1"
	}
	d.add("before", "取上次已交付版本", "visibleInstructionChanges", "var staged", "以前发过的独立文件才会需要撤销。", fmt.Sprintf("A=%q · B=%q", docs[0].Old, docs[1].Old))
	d.add("first", "先试算 A", "probeScopeInstruction", "for _, doc := range group", "A 的判断只能暂存，B 还有可能使整个组的判断失效。", fmt.Sprintf("暂存 %d 项", len(learn.ReviseGroup(docs[:1]))))
	check := "B 确认不存在"
	if docs[1].Unavailable {
		check = "B 不可判断"
	} else if docs[1].Current != "" {
		check = "B=" + docs[1].Current
	}
	d.add("B", "检查同组的 B", "rollbackGroup", "if doc.Unavailable", "读不到和确认删除有不同后果。", check)
	var result []string
	for _, change := range learn.ReviseGroup(docs) {
		result = append(result, change.Slot+" "+change.Action)
	}
	if len(result) == 0 {
		if docs[1].Unavailable {
			result = []string{"回退本组 · 0 条"}
		} else {
			result = []string{"没有变化 · 0 条"}
		}
	}
	d.add("confirm", "发布本组", "retainedInstructionVersionUpdates", "return staged", "练习默认预算足够。进入完整渲染器后还需核对哪些变化确实送达。", strings.Join(result, " · "))
}

func (d *example) visibleExample(mode string) {
	history := []learn.RuleEvent{{Baseline: "root", Version: "v1", Hidden: mode == "compact"}, {Version: "v2"}}
	profile, current := "root", "v2"
	if mode == "changed" {
		current = "v3"
	}
	if mode == "move" {
		profile, current = "sub", ""
	}
	d.Input = "一份基线，一次变更，重建下一次请求"
	prior := "root"
	if history[0].Hidden {
		prior = "已被摘要遮住"
	}
	d.add("surface", "回放有效节点", "visibleBaselineSource", "if event.Hidden", "摘要覆盖旧节点后，这些节点就不能再证明说明仍在当前请求里。", "原基线 · "+prior)
	d.add("identity", "检查相对位置和设置", "workspaceBaselineIdentity", "if event.Baseline", "教学模型把身份缩成一个词。原版实际上比较相对根和配置。", "当前身份 · "+profile)
	d.add("version", "比较版本", "keepVisibleBaseline", "current = event.Version", "最近一次更新仍是 v2。目录变化时先看基线身份。", fmt.Sprintf("历史 v2 · 磁盘 %q", current))
	result := learn.RuleAfterResume(history, profile, current)
	label := map[string]string{"none": "不重发", "reset": "旧说明全部失效", "replace": "只发更新", "baseline": "重建整份说明"}
	d.add("send", "下一个模型请求", "agent/pre-step", "switch {", "对比重启和压缩。两者都会重建进程状态，但只有后者可能把原先的基线遮住。", result+" · "+label[result])
}
