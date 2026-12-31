package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing/iotest"

	"dsh-lesson/learn"
)

// The browser chooses a fixture, never a filesystem path, command or text.
// Only the publish demo writes to disk, in its own private temp directory.
func (d *example) projectExample(mode string) error {
	presets := map[string][]string{
		"page":    {"exact", "small", "none"},
		"literal": {"single", "ambiguous", "all"},
		"publish": {"ok", "broken", "conflict"},
		"observe": {"changed", "fresh", "unseen"},
		"match":   {"exact", "tail", "trim"},
		"preview": {"ready", "bad"},
		"commit":  {"blocked", "first", "ok"},
	}
	allowed := presets[d.Sample]
	if len(allowed) == 0 {
		return errors.New("unknown example")
	}
	if mode == "" {
		mode = allowed[0]
	}
	if !slices.Contains(allowed, mode) {
		return errors.New("unknown project mode")
	}
	switch d.Sample {
	case "page":
		return d.filePage(mode)
	case "literal":
		d.literalEdit(mode)
	case "publish":
		return d.publishNew(mode)
	case "observe":
		d.checkRevision(mode)
	case "match":
		d.lineMatch(mode)
	case "preview":
		d.preview(mode)
	case "commit":
		d.commit(mode)
	}
	return nil
}

func (d *example) filePage(mode string) error {
	budget := map[string]int{"exact": 48, "small": 47, "none": 11}[mode]
	lines := []string{"跳过", "一二三四", "abcd... (line truncated to 4 chars)", "more"}
	page, err := learn.ReadPage(lines, 2, 3, budget)
	if err != nil {
		return err
	}
	d.Input = fmt.Sprintf("read · 从第 2 行起 · %d 字节", budget)
	d.add("offset", "从文件第 2 行开始", "parseReadArgs", "range lines[offset-1:]", "模型给的行号从 1 开始，转换为下标时减 1。", fmt.Sprintf("offset = %d · index = %d", page.First, page.First-1))
	d.add("len", "只算正文", "truncateLine", "cost := len(line)", "第二行是四个汉字。第三行已按单行上限缩短，提示本身也占预算。", fmt.Sprintf("%d + 换行 1 + %d", len(lines[1]), len(lines[2])))
	d.add("budget", "超出就整行留给下次", "consumeLine", "if cost > budget-p.Bytes", "刚好用完仍能收下。与其按请求行数跳转，不如看实际交付了几行。", fmt.Sprintf("交付 %d 行 · 还剩 %d 字节", len(page.Lines), budget-page.Bytes))
	next := fmt.Sprintf("offset=%d", page.Next)
	if page.First == page.Next {
		next = "没有进展"
	}
	d.add("footer", "下一页从哪里开始", "formatReadOutput", "next := offset + len(p.Lines)", "如果下一页仍停在原地，重复同一个请求没有用。", fmt.Sprintf("%d 字节 · %s", page.Bytes, next))
	return nil
}

func (d *example) literalEdit(mode string) {
	before, old, next := "return q + 7", "q + 7", "q * 7"
	if mode != "single" {
		before, old, next = "old old", "old", "$&"
	}
	all := mode == "all"
	d.Input = fmt.Sprintf("%s → %s", old, next)
	d.add("input", "拿到旧串和新串", "parseEditArgs", "if old == \"\"", "搜索串必须非空。空替换值有意义，代表删除。", before)
	count := strings.Count(before, old)
	d.add("matches", "数不重叠的位置", "countOccurrences", "strings.Count", "匹配次数是整份输入的属性，不能只看第一个目标。", fmt.Sprintf("共 %d 处", count))
	got, err := learn.LiteralEdit(before, old, next, all)
	d.add("all", "调用方是否明确说了全改", "applyLiteralEdit", "matches > 1 && !all", "多处且没有指明全改时保留原文。", fmt.Sprintf("replace_all = %t · %s", all, got))
	if err != nil {
		d.add("reject", "把选择权留给调用方", "applyLiteralEdit", "return before, ErrSeveralMatches", "可以补上函数名再试。直接替换第一个会让模型的猜测变成磁盘事实。", fmt.Sprintf("拒绝 · 命中 %d 处", count))
	} else {
		d.add("replace", "交出候选文本", "applyLiteralEdit", "strings.ReplaceAll", "美元符号按字面保留。到这里还没有写磁盘，也没有证明程序正确。", got)
	}
}

func (d *example) publishNew(mode string) error {
	cwd, err := os.MkdirTemp("", "dsh-book-publish-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cwd)
	dir, err := os.OpenRoot(cwd)
	if err != nil {
		return err
	}
	defer dir.Close()
	d.Input = "创建 answer · 只允许新建"
	d.Detail = "Go 在独立临时目录写入，演示结束后清理。浏览器只能切换固定条件。"
	d.add("target", "先打开临时目录", "parseWriteArgs", "!filepath.IsLocal", "目录由程序选择。目标文件名固定，不接收浏览器的路径。", "answer")
	var src io.Reader = strings.NewReader("first")
	if mode == "broken" {
		src = io.MultiReader(strings.NewReader("half"), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	d.add("stage", "把名字和内容分开", "writeFileAtomic", "dir.OpenFile(tmp", "先在同一个目录里独占创建草稿。目标名留给最后一步。", "草稿 → answer")
	err = learn.PublishNew(dir, "answer", src)
	if mode == "broken" {
		entries, e := os.ReadDir(cwd)
		if !errors.Is(err, io.ErrUnexpectedEOF) || e != nil || len(entries) != 0 {
			return errors.New("unexpected partial publication")
		}
		d.add("copy", "源返回半段后中断", "handle.sync", "io.Copy(file, src)", "读取失败时仍须关文件。不能把收到的半段发布出去。", "unexpected EOF")
		d.add("cleanup", "核对实际目录", "writeFileAtomic", "defer dir.Remove(tmp)", "重新列举目录，确认既没有目标也没有临时文件。", "读取中断 · 没有目标")
		return nil
	}
	if err != nil {
		return err
	}
	d.add("sync", "写完再关闭", "handle.sync", "file.Sync()", "检查写入、同步和关闭的错误。同步文件与持久化整个目录是两个不同问题。", "草稿准备完毕")
	prefix := "目标内容 · "
	if mode == "conflict" {
		if e := learn.PublishNew(dir, "answer", strings.NewReader("second")); !errors.Is(e, fs.ErrExist) {
			return errors.New("expected create conflict")
		}
		d.add("collision", "同一名字又来一次创建", "linkFile", "dir.Link(tmp, name)", "第二位提交者不能挤走第一次创建的文件。", "fs.ErrExist")
		prefix = "已存在 · 保留 "
	}
	data, err := dir.ReadFile("answer")
	if err != nil {
		return err
	}
	d.add("link", "重新打开目标", "linkFile", "dir.Link(tmp, name)", "清除临时名字后，目标仍然指向写完整的那份内容。", prefix+string(data))
	return nil
}

func (d *example) checkRevision(mode string) {
	seen := learn.ReadSet{}
	name := "price.go"
	if mode != "unseen" {
		seen[name] = 10
	}
	d.Input = "edit · 报价代码"
	prior, known := seen[name]
	d.add("record", "按会话和路径取记录", "ObservedStateGate", "prior, known := seen[path]", "数字只用来代表版本。Go map 的第二个返回值还告诉我们是否真的读过。", fmt.Sprintf("已知 = %t · 上次 %d", known, prior))
	current := 11
	d.add("change", "编辑器先保存", "versionOf", "if prior != current", "当前文件已经变化。实际版本还比较文件身份和状态变化时间。", "磁盘版本 11")
	if mode == "fresh" {
		seen[name] = current
	}
	d.add("observe", "是否重新读取", "observe", "prior, known := seen[path]", "切换条件，观察重读如何改变本次会话的记录。", fmt.Sprintf("当前读取记录 %d", seen[name]))
	switch result := seen.CheckFile(name, current, false); result {
	case "FS_NOT_OBSERVED":
		d.add("unseen", "尚未建立依据", "requirePresent", "return \"FS_NOT_OBSERVED\"", "另一个会话读过，也不能替当前会话做决定。", result+" · 先读")
	case "FS_STALE_VERSION":
		d.add("stale", "先报告冲突", "requireFile", "return \"FS_STALE_VERSION\"", "旧表达式还在也不能跳过重读。", result+" · 重读")
	default:
		d.add("ok", "允许进入文本匹配", "requireFile", "if prior != current", "通过读取条件还要再核对旧文本，提交时也需要重查。", fmt.Sprintf("版本 %d · 可以改", current))
	}
}

func (d *example) lineMatch(mode string) {
	lines := []string{"header", "soft   ", "soft", "last"}
	if mode == "trim" {
		lines[2] = "other"
	}
	d.Input = "@@ header · 寻找 soft"
	d.add("anchor", "越过锚点", "readUpdate", "if len(lines) == 0", "原版先找锚点。这里从已找到的下一行开始，把起点 1 传给 FindLine。", "header 后 · 下标 1")
	d.add("candidates", "保留末尾的空格", "MATCH_PASSES", "passes := []func", "第 2 行末尾有三个空格。不要在解析时把候选都裁成相同文本。", fmt.Sprintf("%q", lines[1:]))
	d.add("passes", "先精确查完，再放宽", "seekSequence", "range passes", "将放宽规则放在最外层。启用末尾锚点时只能检查最后一个位置。", fmt.Sprintf("尾部锚点 = %t", mode == "tail"))
	at := learn.FindLine(lines, "soft", 1, mode == "tail")
	if at < 0 {
		d.add("miss", "拒绝退回前面", "seekSequence", "start = len(lines) - 1", "最后一行是 last。即使前面有 soft 也不能回头用。", "文件末尾不匹配")
		return
	}
	rule := "精确匹配"
	if lines[at] != "soft" {
		rule = "去掉尾空白"
	}
	d.add("located", "把下标换成文件行号", "seekSequence", "return i", "第一个通过当前规则的候选胜出。文件行号是下标加一。", fmt.Sprintf("%s · 第 %d 行", rule, at+1))
}

func (d *example) preview(mode string) {
	disk := map[string]string{"a": "a"}
	ops := []learn.FileOp{{Kind: "update", Path: "a", Old: "a", New: "b"}, {Kind: "update", Path: "a", Old: "b", New: "c"}}
	if mode == "bad" {
		ops[1].Old = "z"
		ops = append(ops, learn.FileOp{Kind: "delete", Path: "not-here"})
	}
	d.Input = "同一路径 · 两项 Update"
	d.add("draft", "复制初始状态", "Preflight", "maps.Copy(draft, files)", "这里用独立 map。原版第一次碰到一个路径才去读取它。", "磁盘 a · 草稿 a")
	first, _ := learn.Preview(disk, ops[:1])
	if len(first) != 1 {
		return
	}
	d.add("simulate", "预演第一项", "publish", "draft[op.Path] = change.After", "第一项通过，草稿前进一步。当前目录没有改变。", fmt.Sprintf("磁盘 %s · 草稿 %s", disk["a"], first[0].After))
	ready, problems := learn.Preview(disk, ops)
	d.add("check", "第二项查草稿", "simulate", "before, exists := draft[op.Path]", "同一项里的不同片段才会共享最初原文。这里是第二项，应接着第一项往下算。", "已知 b · 寻找 "+ops[1].Old)
	if len(problems) > 0 {
		d.add("collect", "收齐可定位的问题", "preflightPatch", "problems = append", "第二项匹配失败，第三项还要确认待删除的目标是否存在。", fmt.Sprintf("第 %d 项 · %s\n第 %d 项 · %s", problems[0].Number, problems[0].Reason, problems[1].Number, problems[1].Reason))
		d.add("refuse", "一个变更也不交付", "refusalError", "return nil, problems", "发生预检拒绝后不能调用提交函数。", fmt.Sprintf("拒绝 %d 项 · 磁盘仍为 %s", len(problems), disk["a"]))
	} else {
		d.add("ready", "交出变更计划", "executePatch", "return ready, nil", "检查通过仍然只是候选，实际提交前还要验证磁盘条件。", fmt.Sprintf("计划 %d 项 · 磁盘仍为 %s", len(ready), disk["a"]))
	}
}

func (d *example) commit(mode string) {
	names := []string{"blocker", "blocker/inside", "never"}
	if mode == "ok" {
		names[1] = "other/inside"
	}
	ops := make([]learn.FileOp, 0, len(names))
	for _, name := range names {
		ops = append(ops, learn.FileOp{Kind: "add", Path: name, New: "x"})
	}
	ready, _ := learn.Preview(nil, ops)
	disk := map[string]string{}
	d.Input = "依次执行三个创建请求"
	d.Detail = "Go 练习用内存模拟目录冲突。真实目录版本见本章 SDK 实验。"
	d.add("commit", "按请求顺序执行", "commitPatch", "range ready", "完整路径分别通过预检。提交还依赖此时的父目录和权限。", strings.Join(names, " → "))
	report := learn.CommitFiles(ready, func(file learn.PreparedFile) error {
		d.add("try", "尝试一次写入", "commitPatch", "publish(change)", "只有成功返回，才可把这一项计入已完成。", file.Path)
		parent, _, nested := strings.Cut(file.Path, "/")
		if mode == "first" {
			return fs.ErrPermission
		}
		if _, exists := disk[parent]; nested && exists {
			return fs.ErrInvalid
		}
		disk[file.Path] = file.After
		return nil
	})
	if report.Err == nil {
		d.add("ok", "每项都有完成记录", "completedLines", "r.Done = append", "检查真实的回调次数。三个目标名互不妨碍。", fmt.Sprintf("完成 %d · 全部成功", len(report.Done)))
		return
	}
	d.add("failed", "出错的位置", "patchToolValue", "r.Failed, r.Err", "这一项尝试过，不能与后面还没开始的项合并。", report.Failed+" · "+report.Err.Error())
	d.add("skipped", "没有再执行", "renderPatch", "r.Skipped = append", "保留先前已经完成的路径。检查后再决定是否重试。", fmt.Sprintf("完成 %d · 失败 1 · 跳过 %d", len(report.Done), len(report.Skipped)))
}
