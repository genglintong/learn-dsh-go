package main

import (
	"context"
	"errors"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

// Re-enter the launcher from its admit callback. This holds the first
// reservation open at a known point without racing a timer.
func (d *example) spawn(ctx context.Context) error {
	d.Input = "A 启动中 · B 申请"
	var names harness.ChildNames
	accept := func(context.Context, string, string) error { return nil }
	failed := errors.New("example admission failure")
	_, err := learn.StartChild(ctx, &names, nil, "A", func(ctx context.Context, first, _ string) error {
		d.add("Reserve", "A 先占位置", "reserve", "names.Reserve(requested)", "A 尚未返回回执。此时新请求能否用同一个名字？", first)
		_, err := learn.StartChild(ctx, &names, &first, "B", accept)
		if !errors.Is(err, harness.Code("DUPLICATE_AGENT_NAME")) {
			return errors.New("expected duplicate")
		}
		d.add("duplicate", "B 请求同名", "DUPLICATE_AGENT_NAME", `if code != ""`, "占用中的键也算冲突，这次 B 还没进入启动函数。", err.Error())
		next, err := learn.StartChild(ctx, &names, nil, "B", accept)
		if err != nil {
			return err
		}
		d.add("activation", "B 自动选名", "startActivation", "finish(true)", "B 省略名字后取得下一个位置。回执不能告诉我们它的最终答案。", next.Name)
		return failed
	})
	if !errors.Is(err, failed) {
		return errors.New("expected failure before publication")
	}
	d.add("rollback", "A 启动失败", "rollbackUnpublished", "defer finish(false)", "A 没有发布。退出时归还自己的名字，B 仍在执行。", "agent-1 可用")
	retry, err := learn.StartChild(ctx, &names, nil, "C", accept)
	if err != nil {
		return err
	}
	d.add("reuse", "C 重用空位", "release", "return harness.Activation{Kind:", "C 会拿到最小的可用序号。假如 A 失败后没有回滚，C 将叫 agent-3。", retry.Name)
	return nil
}

func (d *example) delivery(ctx context.Context) error {
	d.Input = "启动 A、B · 交付 B、A"
	started := []harness.Activation{{Kind: "activation", Name: "a"}, {Kind: "activation", Name: "b"}}
	d.add("activation", "登记两份回执", "watchLocalSettlement", "waiting[id] = true", "回执给出名字。用它们生成名单，后续每个来源只能交付一次。", "child-a · child-b")
	reg, err := harness.NewRegistry("")
	if err != nil {
		return err
	}
	var messages []harness.Settlement
	for _, job := range []struct{ name, task string }{{"b", "total 3"}, {"a", "status"}} {
		draft, err := harness.Run(ctx, harness.Scripted{}, reg, nil, job.task, 2)
		if err != nil {
			return err
		}
		messages = append(messages, harness.NewSettlement(job.name, draft.Text, nil))
	}
	// Prove that a duplicate fails even though the number of messages matches.
	in := make(chan harness.Settlement, 2)
	in <- messages[0]
	in <- messages[0]
	close(in)
	err = learn.Deliver(ctx, started, in, func(harness.Settlement) error { return nil })
	if !errors.Is(err, learn.ErrNotice) {
		return errors.New("expected duplicate notice")
	}
	d.add("duplicate", "先试两次 B", "senderSessionId", "!waiting[s.SenderSessionID]", "第一次交付后 B 已从集合移除。第二条仍来自 B，即使总数为二也不能结账。", err.Error())
	in = make(chan harness.Settlement, 2)
	in <- messages[0]
	in <- messages[1]
	close(in)
	values := map[string]string{}
	err = learn.Deliver(ctx, started, in, func(n harness.Settlement) error {
		id := n.Source.SenderSessionID
		if len(n.Content) != 3 {
			return learn.ErrNotice
		}
		values[id] = n.Content[2].Text
		d.add("notice", "交付 "+id, "closingText", "handle(notice)", "重开一次 B、A 的有效路径。交给业务的是这位执行者的结束通知，不包含它的完整工具记录。", values[id])
		return nil
	})
	if err != nil {
		return err
	}
	d.add("joined", "按职责合并", "notifySettlement", "delete(waiting, s.SenderSessionID)", "等待集合已空。接收顺序是 B、A，展示顺序仍是状态、金额。原版还要检查父级是否仍在线。", values["child-a"]+" | "+values["child-b"])
	return nil
}
