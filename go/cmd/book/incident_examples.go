package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A mode selects a fixed input, never a PID, path or process action. The
// actual two-process exercise is TestRelayRecovery in cmd/dsh.
func (d *example) incidentExample(mode string) error {
	presets := map[string][]string{
		"relay":   {"ok", "fail"},
		"reclaim": {"all", "one", "again"},
		"prefix":  {"partial", "claim", "start", "done", "bad"},
		"worker":  {"conflict", "blind", "limited", "fresh"},
		"outcome": {"started", "proposed", "finished"},
		"lease":   {"busy", "dead", "broken"},
	}
	allowed := presets[d.Sample]
	if len(allowed) == 0 {
		return errors.New("unknown example")
	}
	if mode == "" {
		mode = allowed[0]
	}
	if !slices.Contains(allowed, mode) {
		return errors.New("unknown recovery mode")
	}
	switch d.Sample {
	case "relay":
		d.relayReceipt(mode)
	case "reclaim":
		d.claimReturn(mode)
	case "prefix":
		d.incompleteStep(mode)
	case "worker":
		d.workerAccess(mode)
	case "outcome":
		d.pendingOutcome(mode)
	case "lease":
		d.leaseHandoff(mode)
	}
	return nil
}

func idList(ids []string) string {
	if len(ids) == 0 {
		return "无"
	}
	return strings.Join(ids, " ")
}

func (d *example) relayReceipt(mode string) {
	d.Input = "price 正在等模型，父级又发了 b"
	in := learn.RelayInbox{Pending: []string{"a"}}
	disk := slices.Clone(in.Pending)
	wakes := 0
	d.add("queue", "先看旧队列", "sendMessage", "func (in *RelayInbox) EnqueueRelay", "发送者只能确认消息交给了谁。先不要猜目标什么时候读到它。", "收件箱 a · 新消息 b")
	err := in.EnqueueRelay("b", func(start int, id string) error {
		d.add("persist", "确定插入位置", "enqueueLive", "persist(len(in.Pending), id)", "a 还在队列里。Go 等写入返回才公布新状态。原版先有内存事件，JSONL 写入可以晚到。", fmt.Sprintf("start = %d · ID = %s", start, id))
		if mode == "fail" {
			return errors.New("disk full")
		}
		disk = append(disk, id)
		return nil
	}, func() { wakes++ })
	if err != nil {
		d.add("failure", "写入失败", "drainLive", "return err", "Go 拒绝这次接收。原版的后台批次若失败会保留待写数据，让下一次刷新报告错误。", "磁盘 "+idList(disk))
	} else {
		d.add("persisted", "核对完整记录", "LIVE_WRITE_BATCH_MAX_DELAY_MS", "in.Pending = append", "此处 Go 已完成写入。探测原版要等到看到完整记录，计时器的 200 毫秒不能证明写入成功。", "磁盘 "+idList(disk))
	}
	anchor := "wake()"
	if err != nil {
		anchor = "return err"
	}
	d.add("wake", "数唤醒次数", "sendMessage", anchor, "只能在新状态可见以后唤醒。下一章才讨论真正把消息从队列里拿走。", fmt.Sprintf("队列 %s · 唤醒 %d 次", idList(in.Pending), wakes))
}

func (d *example) claimReturn(mode string) {
	d.Input = "认领 a、b 后中断，尚无 step/start"
	waiting := []string{"c"}
	var step []string
	if mode == "one" {
		step = []string{"b"}
	}
	if mode == "again" {
		waiting = []string{"a", "b", "c"}
	}
	d.add("claim", "沿事件还原取出顺序", "claim", "func ReturnClaims", "一次提议可以认领多条。即使已有上一步，也要等本次 step/start 才消费这一批。", "已取出 a b")
	d.add("fold", "两条队列都要查", "foldInboxSplice", "range [][]string", "恢复函数也可能在归还之后再被重启。按 ID 去重，内容恰好相同不够。", "next-turn "+idList(waiting)+" · next-step "+idList(step))
	prefix := learn.ReturnClaims([]string{"a", "b"}, waiting, step)
	d.add("filter", "得到要放回的前缀", "returnClaim", "if !queued[id]", "按原切片顺序过滤，不能按 map 的遍历顺序重建。", "需要归还 "+idList(prefix))
	d.add("prepend", "放在旧队列前面", "restoreInterrupted", "return prefix", "重新排队与立即发 HTTP 请求是两步。原来的 c 不应该抢在已取出的消息之前。", "队首 "+idList(prefix)+" · 原队列 "+idList(waiting))
}

func (d *example) incompleteStep(mode string) {
	d.Input = "固定两条输入，只移动崩溃位置"
	ids := []string{"a", "b"}
	opened := mode != "claim"
	recorded := map[string][]string{"partial": {"a"}, "done": ids, "bad": {"b"}}[mode]
	d.add("proposal", "收件箱已减去两条", "preStep", "func InspectCut", "准备阶段还要组装上下文。这个位置足以让进程退出。", "认领 a b")
	d.add("boundary", "这一批之后有没有开步", "inboxProjectionDefinition", "if !opened", "判断的是本次提议，不能只看整个回合有没有执行过步骤。", fmt.Sprintf("step/start = %t", opened))
	d.add("tail", "逐条核对已记输入", "openTurnClosers", "func InspectCut", "恢复只能相信现存的 user/message。模型是否拿到过请求还需要其他证据。", "user/message "+idList(recorded))
	r, err := learn.InspectCut(ids, opened, recorded)
	if err != nil {
		d.add("reject", "第二条不能冒充第一条", "inboxProjectionDefinition", "unexpected input order", "原版投影按事件推进。课程练习还检查已有输入确实是有序前缀。", "拒绝 · 输入次序错误")
	} else if len(r.Requeue) > 0 {
		d.add("restore", "没有开步，可以归还", "interruptedTurnClosers", "Requeue: slices.Clone", "中断收尾保留尚未开步的认领。让恢复后的代理决定什么时候继续。", "归还 "+idList(r.Requeue)+" · 历史 "+idList(r.History))
	} else {
		d.add("finish", "补收尾，保留真实前缀", "interruptedTurnClosers", "History: slices.Clone", "开步已经清掉认领。未记录项只用来标记证据缺口，不还原成新请求。", "历史 "+idList(r.History)+" · 未记录 "+idList(r.Unrecorded))
	}
}

func (d *example) workerAccess(mode string) {
	d.Input = "父级刚读过 price.go 第 1 版"
	path := "price.go"
	lead := learn.FileDesk{Versions: map[string]int{path: 1}, Seen: learn.ReadSet{}, CanWrite: true}
	lead.Observe(path)
	d.add("read", "先把读取记录归给父级", "ObservedStateGate", "s.Seen[path] =", "一次读取只能更新执行这次读的会话。", "项目 1 · 父级已读 1")
	child := lead.NewWorker(mode != "limited")
	d.add("mount", "检查子任务工具范围", "applyChildComposition", "func (lead *FileDesk) NewWorker", "原版可以按预设组装工具。这里把工具选择简化成是否允许写。", fmt.Sprintf("允许写入 = %t", child.CanWrite))
	d.add("scope", "共享项目，分开观察", "captureDelegatedPolicyOverrides", "Seen: make(ReadSet)", "创建那一刻确定允许做什么。父级的读取不能替代子任务自己的证据。", fmt.Sprintf("项目版本 %d · 子级已读 %d 个文件", child.Versions[path], len(child.Seen)))
	if mode != "blind" {
		child.Observe(path)
	}
	result := child.EditVersion(path)
	if result != "" {
		anchor := "return code"
		if mode == "limited" {
			anchor = "return \"FS_PERMISSION_DENIED\""
		}
		d.add("deny", "没有写入", "requirePresent", anchor, "只读的子任务缺少权限。允许写的子任务也得先亲自读取现有文件。", "子级保存 · "+result)
		return
	}
	d.add("version", "子任务已经保存", "requirePresent", "s.Versions[path]++", "同一项目的版本前进了。父任务的已读版本仍是 1。", fmt.Sprintf("项目 %d · 父级已读 %d", lead.Versions[path], lead.Seen[path]))
	if mode == "fresh" {
		lead.Observe(path)
		d.add("refresh", "父级重新确认内容", "ObservedStateGate", "s.Seen[path] =", "实际操作时还要根据新内容重新决定要改什么。", fmt.Sprintf("父级已读 %d", lead.Seen[path]))
	}
	result = lead.EditVersion(path)
	if result == "" {
		result = fmt.Sprintf("版本 %d", lead.Versions[path])
	}
	d.add("guard", "父级尝试保存", "requirePresent", "s.Seen.CheckFile", "写之前核对的是当前调用者的读取记录和现在的文件。", "父级保存 · "+result)
}

func (d *example) pendingOutcome(mode string) {
	d.Input = "子任务想保存一份报价"
	a := learn.ToolAttempt{ID: "save", StartSeq: 18, Settled: mode == "finished"}
	if mode == "proposed" {
		a.StartSeq = 0
	}
	d.add("proposal", "先只看模型的建议", "ToolCallRecovery", "func CloseCalls", "assistant/message 里的工具请求会占一个结果位置。这里还不能说文件改过。", "save · 等待结果")
	d.add("observe", "分开核对开始与完成", "observe", "range attempts", "只有 tool/call 能证明运行时记过起点。另查有无对应的 tool/result。", fmt.Sprintf("起点序号 %d · 已有结果 %t", a.StartSeq, a.Settled))
	results := learn.CloseCalls([]learn.ToolAttempt{a})
	if len(results) == 0 {
		d.add("skip", "这项不欠结果", "results", "if call.Settled", "原日志已能组成一问一答。重复恢复不增加新消息。", "已经完成 · 无须补写")
		return
	}
	r := results[0]
	d.add("record", "为缺失的位置补结果", "results", "out = append", "这里只组装记录，没有执行文件工具的入口。", fmt.Sprintf("调用 %s · 关联序号 %d", r.ID, r.StartSeq))
	if r.StartSeq > 0 {
		d.add("verify", "日志不能回答磁盘现状", "TOOL_OUTCOME_UNKNOWN", "if call.StartSeq > 0", "让下一步读文件核查。盲目重试可能覆盖另一位写者的成果。", r.Code+" · 先核对文件")
	} else {
		d.add("absent", "没有已记开始事件", "ToolCallRecovery", "code := \"TOOL_NOT_STARTED\"", "这个结论只针对持久记录。是否重试仍由上层依据操作语义决定。", r.Code+" · 没有开始记录")
	}
}

func (d *example) leaseHandoff(mode string) {
	d.Input = "库存结果已入队，尝试接手原会话"
	held := mode == "busy"
	calls := 0
	d.add("pending", "最后一次交付停在哪里", "notifySettlement", "func WithOwnership", "父级还在等模型，库存结果已进入 next-step，接手前不能擅自追加收尾。", "通知 1 条 · 未消费")
	err := learn.WithOwnership(func() (func(), error) {
		d.add("try", "尝试取得独占写权", "acquire", "release, err := acquire()", "这个界面用布尔值代替内核锁。真实实验会启动两个进程。", fmt.Sprintf("已有写者 = %t", held))
		if held {
			return nil, errors.New("busy")
		}
		held = true
		return func() { held = false }, nil
	}, func() error {
		calls++
		d.add("own", "现在才能检查和修复", "SessionWriteLease", "return repair()", "先锁住同一份日志，再考虑补写。看到锁文件本身不能判断所有权。", "只有当前写者")
		if mode == "broken" {
			return errors.New("damaged")
		}
		return nil
	})
	if calls == 0 {
		d.add("reject", "活着的写者仍然持有锁", "acquire", "return err", "已有写者时保留原日志，不能根据文件年龄夺走写权。", fmt.Sprintf("无法接手 · 修复 %d 次", calls))
		return
	}
	state := "接手成功"
	if err != nil {
		state = "修复失败"
	}
	if held {
		state += " · 尚未释放"
	} else {
		state += " · 已释放"
	}
	d.add("release", "退出路径都要释放", "release", "defer release()", "小练习把修复当作整个访问周期。SDK 成功打开时会把释放责任交给会话，直到关闭。", state)
}
