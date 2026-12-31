package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"dsh-lesson/learn"
)

// Keep all examples in memory. In particular, the cleanup exercise uses
// recorded facts and the save function only counts calls.
func (d *example) spillExample(mode string) error {
	modes := map[string][]string{
		"locator": {"slash", "literal", "dot", "unicode", "empty"},
		"expire":  {"edge", "newer", "root", "exact"},
		"units":   {"mix", "ascii", "more", "emoji", "empty"},
		"ends":    {"mix", "both", "single", "full", "same"},
		"footer":  {"room", "only", "small", "read", "failure", "edge"},
		"reopen":  {"saved", "denied", "failed", "short"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown spill mode")
	}
	switch d.Sample {
	case "locator":
		d.locatorExample(mode)
	case "expire":
		d.expireExample(mode)
	case "units":
		d.unitsExample(mode)
	case "ends":
		d.endsExample(mode)
	case "footer":
		d.footerExample(mode)
	case "reopen":
		d.reopenExample(mode)
	}
	return nil
}

func (d *example) locatorExample(mode string) {
	raw := map[string]string{"slash": "A/B", "literal": "A~002FB", "dot": "..", "unicode": "图😀", "empty": ""}[mode]
	d.Input = fmt.Sprintf("建议名 %q", raw)
	d.add("name", "区分建议名与根目录", "privateRoot", "func SuggestedName(", "根目录和会话目录由宿主选择。此处只把工具给出的建议名处理成单个文件名片段。", fmt.Sprintf("raw = %q", raw))
	units := utf16.Encode([]rune(raw))
	at := "for _, unit := range"
	if raw == "" {
		at = `if raw == ""`
	}
	d.add("units", "按原版的字符串单位读", "encodeSegment", at, "斜线和转义符自身都要编码。表情可能占两个单元。空名字有一个保留写法。", fmt.Sprintf("UTF-16 = %04X", units))
	at = "return b.String()"
	if raw == "" {
		at = `return "~"`
	}
	d.add("namepart", "只交付一个路径段", "encodeSegment", at, "上一级路径的双点有特殊意义，两个点都要编码。文件中普通的扩展名仍保留。", learn.SuggestedName(raw))
}

func (d *example) expireExample(mode string) {
	items := []learn.SavedEntry{{Name: "old", Regular: true, Managed: true, Modified: 3}, {Name: "edge", Regular: true, Managed: true, Modified: 5}, {Name: "new", Regular: true, Managed: true, Modified: 9}, {Name: "alias", Managed: true, Modified: 2}, {Name: "note", Regular: true, Modified: 1}}
	trusted := mode != "root"
	cutoff := map[string]int64{"edge": 5, "newer": 6, "root": 5, "exact": 3}[mode]
	d.Input = fmt.Sprintf("可信目录 %t · 早于 %d · old 3 / edge 5 / new 9 / 链接 2 / 其他 1", trusted, cutoff)
	d.add("cutoff", "先记录截止时刻", "runCleanup", "func ExpiredFiles(", "测试直接给出固定时间，便于手算严格早于和恰好等于截止时刻时的不同选择。", fmt.Sprintf("cutoff = %d", cutoff))
	d.add("trust", "目录可以交给清理函数吗", "isTrustedDirectory", "if !trusted", "目录不可信就返回空列表，先看父目录能否信任，再考虑里面的某一个文件。", fmt.Sprintf("trusted = %t", trusted))
	at := "return expired"
	if !trusted {
		at = "return nil"
	} else {
		d.add("file", "再看每个项目", "sweepSessionDir", "e.Regular && e.Managed", "两项比截止时间老得多，却都不能动。一项是链接，另一项没有托管标记。", "参与比较 · old edge new")
	}
	names := strings.Join(learn.ExpiredFiles(trusted, cutoff, items), " ")
	if names == "" {
		names = "无"
	}
	d.add("final", "列出候选文件", "sweepSessionDir", at, "这里仅列出符合要求的项目。网页不会访问或删除本机目录中的任何文件。", names)
}

func (d *example) unitsExample(mode string) {
	s := map[string]string{"mix": "X中😀", "ascii": "ABCD", "more": "X中😀!", "emoji": "😀😀😀", "empty": ""}[mode]
	m := learn.MeasureText(s)
	d.Input = fmt.Sprintf("单个文本块 %q", s)
	d.add("count", "先看实际落盘长度", "estimateContent", "func MeasureText(", "Go 字符串的长度按字节计算，和逐个读取字符时循环执行的次数可能不同。", fmt.Sprintf("len = %d · 码点 %d", len(s), len([]rune(s))))
	d.add("units", "累加 UTF-16 单元数", "CHARS_PER_TOKEN", "for _, r := range text", "每个普通英文字母和这里的汉字都算一个单元，当前例子中的表情要算两个。", fmt.Sprintf("units = %d", m.Units))
	d.add("meter", "整块向上取整再加开销", "estimateContent", "return TextMeasure{", "每块单付四个，再按每四个单元一组向上取整。这里采用的是工具内容估算。", fmt.Sprintf("%d 字节 · %d 单元 · %d token", m.Bytes, m.Units, m.Tokens))
}

func (d *example) endsExample(mode string) {
	s, n := "abc😀xyz", 10
	switch mode {
	case "mix":
		s = "abcd中😀efgh"
	case "single":
		n = 9
	case "full":
		n = 11
	case "same":
		s = "abcdef"
	}
	d.Input = fmt.Sprintf("%s · 预算 %d", s, n)
	r := learn.KeepEnds(s, n)
	d.add("left", "先给头部向上取整的一半", "retainContent", "(budget+1)/2", "加入下一个完整码点后再估算。头部装不下的时候，未加入的字符还留在原处。", fmt.Sprintf("头部 %d · %q", (n+1)/2, r.Head))
	d.add("rest", "缩短待选范围", "headCharacters", "text = text[n:]", "尾部只能在头部用剩的范围里选取。对六个字母的例子，观察还剩几个字符。", fmt.Sprintf("剩下 %q", s[len(r.Head):]))
	d.add("right", "从后往前放入尾部", "headCharacters", "utf8.DecodeLastRuneInString", "从末尾选中的码点需要放到现有尾部的前面。若已没有候选字符，这个循环会跳过。", fmt.Sprintf("尾部 %d · %q", n/2, r.Tail))
	if r.Tail == "" {
		r.Tail = "∅"
	}
	d.add("missing", "用剩余字节报告省略量", "omittedBytes", "out.Missing = len(text)", "选取内容时两边都要算预算，报告缺失量时换回 UTF-8 字节。空集符号表示没有尾部。", fmt.Sprintf("%s | %s · 省略 %d 字节", r.Head, r.Tail, r.Missing))
}

func (d *example) footerExample(mode string) {
	tool := "grep"
	if mode == "read" {
		tool = "read"
	}
	cap := map[string]int{"room": 36, "only": 6, "small": 4, "read": 1, "failure": 36, "edge": 23}[mode]
	body := strings.Repeat("abcd", 100)
	calls := 0
	ok := mode != "failure"
	d.Input = fmt.Sprintf("%s · 正文 400 个字母 · 额度 %d · 可保存 %t", tool, cap, ok)
	plan := learn.PlanNotice(tool, body, cap, func() (string, bool) { calls++; return "12345678", ok })
	d.add("input", "哪些工具要跳过", "tools/post-execute", `if tool == "read"`, "先跳过分段读取。再看正文是否真的超限，能完整展示的正文无需额外保存。", fmt.Sprintf("%s · 估算 %d", tool, learn.MeasureText(body).Tokens))
	at := "notice, ok := save()"
	if calls == 0 {
		at = `return ResultPlan{Action: "inline"}`
	}
	d.add("save", "记录实际保存次数", "bound", at, "保存动作在判断地址长度之前。零次表示跳过，一次也可能对应写文件失败。", fmt.Sprintf("保存 %d 次", calls))
	at = "if !ok ||"
	if calls == 0 {
		at = `return ResultPlan{Action: "inline"}`
	}
	if plan.Action != "inline" {
		d.add("reserve", "先为说明预留位置", "worstNotice", "left := cap - reserve", "间隔和带换行的提示各占七个。只剩几个位置时可以直接展示一条裸提示。", fmt.Sprintf("%d - 14 = %d", cap, cap-14))
		at = `return ResultPlan{Action: "notice"}`
		if plan.Action == "ends" {
			at = `return ResultPlan{"ends", left}`
		}
	}
	d.add("choice", "选定交付方式与正文额度", "bound", at, "中间的数表示留给首尾的额度。返回原文或只展示取回地址时，都不再分配首尾。", fmt.Sprintf("%s · %d · 保存 %d 次", plan.Action, plan.BodyBudget, calls))
}

func (d *example) reopenExample(mode string) {
	r := learn.SearchReceipt{Accepted: mode != "denied", Page: "p1", Complete: "p1\np2", Cut: mode != "short"}
	calls := 0
	saved := ""
	result := learn.FinishPage(r, func(all string) (string, bool) {
		calls++
		if mode == "failed" {
			return "", false
		}
		saved = all
		return "saved.txt", true
	})
	d.Input = fmt.Sprintf("已接受 %t · 首屏 %s · 还有下一页 %t · 可以写入 %t", r.Accepted, r.Page, r.Cut, mode != "failed")
	d.add("accepted", "回执已被接受吗", "acceptedDirectCallValue", "if !r.Accepted", "后置检查仍可能拦住这次结果。等到回执被接受，再考虑是否需要写出完整清单。", fmt.Sprintf("accepted = %t", r.Accepted))
	at := "if !r.Cut"
	if !r.Accepted {
		at = `return "blocked"`
	}
	d.add("pages", "检查是否有页外内容", "previewedAll", at, "被拦住就停下，只有一页时也可以直接交付。两种情况都不需要调用保存函数。", fmt.Sprintf("写入尝试 %d 次", calls))
	switch mode {
	case "short":
		at = "return r.Page"
	case "saved", "failed":
		d.add("write", "检查真正保存的内容", "trySaveFormattedResult", "save(r.Complete)", "交给保存函数的是整份格式化清单。实际保存失败时，没有可以发布的取回地址。", fmt.Sprintf("已保存 %q", saved))
		at = `return r.Page + "\nread "`
		if mode == "failed" {
			at = `return r.Page + "\nnarrow search"`
		}
	}
	d.add("result", "把下一步交给模型", "formatGrepOutput", at, "保存成功提供地址，保存失败建议缩小范围重新查询。这里的 p1 只是当前首屏。", fmt.Sprintf("%s · 写 %d 次", strings.ReplaceAll(result, "\n", " · "), calls))
}
