package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (d *example) observationsExample(mode string) error {
	modes := map[string][]string{
		"watchoffset": {"inside", "boundary", "end"},
		"watchtail":   {"lost", "edge", "smaller"},
		"watchbudget": {"cold", "partial", "done"},
		"watchscope":  {"own", "other", "public", "all"},
		"watchevent":  {"single", "repeat", "missing"},
		"watchremove": {"closed", "stopping", "foreign", "killed"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown observations mode")
	}
	switch d.Sample {
	case "watchoffset":
		d.watchoffsetExample(mode)
	case "watchtail":
		d.watchtailExample(mode)
	case "watchbudget":
		d.watchbudgetExample(mode)
	case "watchscope":
		d.watchscopeExample(mode)
	case "watchevent":
		d.watcheventExample(mode)
	case "watchremove":
		d.watchremoveExample(mode)
	}
	return nil
}

func (d *example) watchoffsetExample(mode string) {
	blocks := []string{"a", "价7", "Q"}
	from := map[string]int{"inside": 2, "boundary": 5, "end": 6}[mode]
	d.Input = fmt.Sprintf("从 %d 开始看 %v", from, blocks)
	out := learn.SeenChunks(blocks, from)
	result := strings.Join(out, " · ")
	if len(out) == 0 {
		result = "空"
	}
	d.add("offset", "取本窗口的位置", "readAt", "func SeenChunks", "两个窗口可以提交不同偏移。观察者只需要记住自己上次获得的末尾位置。", fmt.Sprintf("起点 %d", from))
	d.add("end", "按字节累计块尾", "append", "end += len(block)", "第一个块占一个字节，第二个块占四个字节。第二块的末端恰好也是第三块的开头。", fmt.Sprintf("第二块结束于 %d", len(blocks[0])+len(blocks[1])))
	d.add("whole", "交回所有相交的块", "readFrom", "end > from", "请求位置落在一个汉字里也不要切开它。只排除末端小于或等于请求位置的块。", result)
}

func (d *example) watchtailExample(mode string) {
	from := 0
	kept := []string{"🍐", "BCDE"}
	if mode != "lost" {
		from = 7
	}
	if mode == "smaller" {
		kept = kept[1:]
	}
	d.Input = fmt.Sprintf("末端 15 · 从 %d 查看 · 剩下 %v", from, kept)
	start, lost := learn.LostPrefix(15, kept, from)
	flag := "连续"
	if lost {
		flag = "有缺口"
	}
	d.add("total", "保留全流长度", "trim", "earliest := total", "丢弃的是本机不再保存的内容，流末尾仍按从开始到现在出现过的所有字节来算。", "累计 15 字节")
	d.add("actual", "用真实保留量倒推", "utf8Tail", "earliest -= len(part)", "表情可能跨过预算边界，实际保住的字节有时少于预算。必须用保留下来的块计算。", fmt.Sprintf("保留 %d 字节", 15-start))
	d.add("loss", "比较读者的起点", "lossy", "return earliest, from < earliest", "同一批输出可以让老窗口顺利续上，让从零开始的窗口发现已经错过一段。", fmt.Sprintf("最早 %d · %s", start, flag))
}

func (d *example) watchbudgetExample(mode string) {
	cursor := map[string]int{"cold": 0, "partial": 9, "done": 15}[mode]
	d.Input = fmt.Sprintf("共 15 · 模型已读 %d · 结算预算 4", cursor)
	keep := learn.UnreadFloor(15, cursor, 4)
	d.add("unseen", "单独读模型位置", "modelCursor", "unseen := total - cursor", "观察者查看多少次都不改变这个位置。模型还没领过的长度需要在结算时单独计算。", fmt.Sprintf("模型未读 %d", 15-cursor))
	d.add("limit", "比较两个数字", "readJob", "if unseen > settled", "如果仍有待领取的内容，结算容量暂时需要让出空间。先前已经丢掉的数据不会重现。", fmt.Sprintf("按未读量保护 %t", 15-cursor > 4))
	d.add("terminal", "给保留策略一个目标", "emitOutput", "return settled", "终态还要发最后一次输出通知。第一次真正消费之后，才可以按较小预算保留。", fmt.Sprintf("目标 %d 字节", keep))
}

func (d *example) watchscopeExample(mode string) {
	owner := map[string]string{"own": "A", "other": "B", "all": "B", "public": ""}[mode]
	all := mode == "all"
	d.Input = fmt.Sprintf("观察者 A · 所有者 %q", owner)
	result := "不可见"
	if learn.WatchVisible("A", owner, all) {
		result = "可见"
	}
	d.add("filter", "先选订阅范围", "JobEventFilter", "if all", "普通会话只订阅自己的工作。只有明确选择全局视图的宿主才使用全部事件。", fmt.Sprintf("全部 %t", all))
	d.add("shared", "识别无主记录", "emit", "if owner == \"\"", "没有关联会话的作业也出现在普通所有者视图里。空所有者与其他人的标识要分开。", fmt.Sprintf("共享 %t", owner == ""))
	d.add("owner", "核对事件与调用者", "assertAccess", "return owner == viewer", "过滤通知只决定发给谁。直接带着一个编号来查询时，读取入口仍要单独检查。", result)
}

func (d *example) watcheventExample(mode string) {
	ids := []int{1, 2, 3}
	stop := 2
	if mode == "missing" {
		stop = 4
	}
	d.Input = fmt.Sprintf("订阅 %v · 关闭 %d", ids, stop)
	out := learn.Unsubscribe(ids, stop)
	after := out
	if mode == "repeat" {
		after = learn.Unsubscribe(out, stop)
	}
	d.add("token", "一次订阅一个编号", "subscribe", "var active []int", "两个窗口可以用同一个回调，但每次登记要拿到独立的注销标识。", fmt.Sprint(ids))
	d.add("leave", "只跳过指定的订阅", "listener", "if id != stop", "后面的窗口仍然可以看到作业变化。已经移除的项目再注销一次，对其余监听没有影响。", fmt.Sprint(out))
	d.add("alive", "让其余回调继续", "deliver", "return active", "当前列表之外的监听不再收到通知，仍然活动的回调即使个别报错也不应妨碍其他人。", fmt.Sprint(after))
}

func (d *example) watchremoveExample(mode string) {
	status := map[string]string{"closed": "completed", "stopping": "stopping", "killed": "killed", "foreign": "completed"}[mode]
	visible := mode != "foreign"
	ids := []string{"A", "B", "C"}
	d.Input = "移除 B · " + status
	out := learn.ForgetJob(ids, "B", status, visible)
	d.add("access", "检查当前调用者", "remove", "drop := visible", "必须有权看到目标，才能决定能否移除。模型看不见的作业也不能凭猜到的编号删除。", fmt.Sprintf("可见 %t", visible))
	d.add("settle", "等待终态", "disposeAll", "if drop && id == target", "停止中的作业还可以产生最后一条结果。等所有工作都结束再移除它在界面里的位置。", fmt.Sprintf("可移除 %t", len(out) < len(ids)))
	d.add("remove", "只保留其他作业", "drop", "return keep", "一条移除事件使外部列表跟上已提交的状态，不会删除原先落盘的历史记录。", strings.Join(out, " · "))
}
