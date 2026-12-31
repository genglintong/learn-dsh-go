package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"dsh-lesson/learn"
)

// The reader runs the small Go exercises with fixed, local inputs. A mode
// changes one condition. No arbitrary recipient, path or timeout is accepted.
func (d *example) controls(ctx context.Context, mode string) error {
	r := learn.Roster{RootID: "desk", Limit: 1, Catalog: []learn.Member{{ID: "p1", Name: "price", Label: "check price", CreatedAt: 9}}, Live: map[string]bool{"p1": true}}
	switch d.Sample {
	case "roster":
		if mode != "" && mode != "released" && mode != "draining" {
			return errors.New("unknown roster mode")
		}
		d.Input = "list_agents · 上限 1"
		busy := r.Inspect(true)
		d.add("catalog", "认出收件人", "observeSession", "range r.Catalog", "先从父目录找到能继续追问的孩子。重启可以从这里恢复名字。", "price → p1")
		d.add("activation", "查看查价占位", "reserve", "len(r.Live)", "查价和父级都在执行。根只占一行名单，孩子占一个名额。", busy.String())
		r.Live["p1"] = false
		d.add("turn/end", "回合先停下", "statusOf", "r.Live[member.ID]", "查价结束。子执行者还要关掉文件和交付结果，键在，但值已变成 false。", r.Inspect(true).String())
		if mode != "draining" {
			delete(r.Live, "p1")
		}
		now := r.Inspect(true)
		d.add("list_agents", "重看名单", "listDescendants", "add(member.Name", "收尾前后都能看到 price。切换条件，比较第一行的占用数。", now.String())
		next := "还要等"
		if now.Available() {
			next = "可以派 stock"
		}
		d.add("capacity", "还能启动吗", "capacityOf", "c.Running < c.Limit", "查询只能回答这个时刻的容量。真正启动之前还要再申请一次。", fmt.Sprintf("%s · %d/%d", next, now.Running, now.Limit))
	case "wake":
		return d.wake(ctx, mode)
	case "followup":
		return d.followup(r, mode)
	case "interrupt":
		return d.interrupt(ctx, mode)
	default:
		return errors.New("unknown example")
	}
	return nil
}

func (d *example) wake(ctx context.Context, mode string) error {
	d.Input = "wait_agent · 收件箱"
	d.Detail = "只演示 Go 邮箱。用 0 时长演示到期，实际 SDK 最短等待 10 秒。"
	var box learn.StepMailbox
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timeout := time.Second
	d.add("inbox", "新建空邮箱", "waitForInput", "type StepMailbox struct", "先区分本轮新增的消息和留给未来回合的普通任务。这里只观察前者。", "pending = []")
	switch mode {
	case "", "pending":
		box.Post("m1")
		d.add("insert", "先投入 m1", "sendWaking", "b.pending = append", "消息比等待来得早。此时没人订阅，仍有 pending 保存它。", "pending = [m1]")
	case "timeout":
		timeout = 0
		d.add("subscribe", "等待新消息", "onInput", "ready := b.ready", "没有新输入，在锁内记下通道，释放锁后等到期。", "pending = []")
	case "cancel":
		cancel()
		d.add("cancel", "调用者放弃", "offInbox", "case <-ctx.Done()", "撤销本次等待。邮箱本身仍然可以接收后来投递的消息。", "ctx 已取消")
	default:
		return errors.New("unknown wake mode")
	}
	timedOut, err := box.Wait(ctx, timeout)
	switch {
	case errors.Is(err, context.Canceled) && mode == "cancel":
		d.add("wait", "报告取消", "offInbox", "return false, ctx.Err()", "取消和计时到期的调用方不同。再投递一条 after，验证收件箱仍可用。", err.Error())
		box.Post("after")
	case err != nil:
		return err
	case timedOut:
		d.add("wait", "计时结束", "offInbox", "case <-timer.C:", "没有可交付的消息。计时结束正常返回，保留邮箱。", "timedOut = true")
	default:
		d.add("wait", "观察到就绪", "agent.inbox.nextStep", "if len(b.pending) > 0", "Wait 只观察。现在又投递 m2，预测下一步能领到几条。", "timedOut = false")
		box.Post("m2")
	}
	d.add("claim", "下一步认领", "agent.inbox.nextStep", "b.pending = nil", "在这里才取走全部 ID。再认领一次将得到空切片。", fmt.Sprintf("认领 %v", box.Claim()))
	return nil
}

func (d *example) followup(r learn.Roster, mode string) error {
	d.Input = "send_message · price"
	saved := learn.StoredChild{ID: "p1", Parent: "desk", CreatedAt: 9, Mode: "continuable", Provider: "spawn"}
	r.Live = nil
	switch mode {
	case "", "same":
	case "changed":
		saved.CreatedAt++
	case "active":
		r.Live = map[string]bool{"p1": true}
	default:
		return errors.New("unknown followup mode")
	}
	d.add("resolve", "在本树找名字", "resolveName", "member.Name != address", "price 只是请求给出的名字。查父目录才知道可以检查哪个 ID。", "price → p1 · 创建时刻 9")
	reads := 0
	plan, err := r.RouteFollowup("price", func(id string) (learn.StoredChild, error) {
		reads++
		if id != saved.ID {
			return learn.StoredChild{}, learn.ErrNoMember
		}
		return saved, nil
	})
	d.add("owner", "先找写入者", "deliverToMember", "_, live := r.Live", "已有执行者会继续持有写锁。只有它退出后才能讨论重新打开这份记录。", fmt.Sprintf("现有执行者 %d", len(r.Live)))
	var label, ref, anchor, why string
	switch {
	case errors.Is(err, learn.ErrNoMember):
		label, ref, anchor, why = err.Error(), "restoreTarget", "return DeliveryPlan{}, ErrNoMember", "旧档创建时刻与目录冲突。在提交新消息或尝试任何修复之前拒绝。"
	case err != nil:
		return err
	case plan.Resume:
		label, ref, anchor, why = "续接 "+plan.ID, "restoreTarget", "Resume: true", "这次需要启动执行者，保留原来的 ID 和历史，不再发布第二条成员记录。"
	default:
		label, ref, anchor, why = "原进程接收 "+plan.ID, "agent.steer", "return DeliveryPlan{ID: member.ID}, nil", "无需再打开文件。工作中的收件人从下一步拿到追问。"
	}
	if reads > 0 {
		d.add("header", "核对创建记录", "resolveCreationAncestry", "saved.CreatedAt != member.CreatedAt", "比较父级、创建时刻和本地恢复模式。仅仅 ID 相同还不够。", fmt.Sprintf("父级 %s · 创建时刻 %d", saved.Parent, saved.CreatedAt))
	}
	d.add("send_message", "决定怎么投递", ref, anchor, why, fmt.Sprintf("%s · 读档 %d 次", label, reads))
	return nil
}

func (d *example) interrupt(ctx context.Context, mode string) error {
	if mode != "" && mode != "lead" && mode != "sibling" {
		return errors.New("unknown interrupt mode")
	}
	caller := "desk"
	if mode == "sibling" {
		caller = "s1"
	}
	d.Input = "interrupt_agent · " + caller + " → p1"
	price, stopPrice := context.WithCancelCause(ctx)
	defer stopPrice(nil)
	stock, stopStock := context.WithCancelCause(ctx)
	defer stopStock(nil)
	live := learn.LiveTurns{Root: "desk", Cancel: map[string]context.CancelCauseFunc{"p1": stopPrice, "s1": stopStock}}
	d.add("target", "定位当前工作", "interrupt_agent", "stop := t.Cancel[target]", "两个孩子各有一个停止函数。只取查价这次请求对应的函数。", "price → p1 · stock → s1")
	d.add("caller", "核对请求者", "authority.agent", "if caller == target", "请求者由运行器提供。桌面上的两项任务只有同一个父级 desk。", "caller = "+caller)
	err := live.Interrupt(caller, "p1")
	switch {
	case errors.Is(err, learn.ErrNoAuthority) && price.Err() == nil && stock.Err() == nil:
		d.add("authority", "兄弟无权停止", "activation.ancestors", "if caller != t.Root", "能和 price 通信不代表有权中断它。检查两个 context 都未取消。", "UNAUTHORIZED · 两个都继续")
	case err == nil && errors.Is(context.Cause(price), learn.ErrParentStop) && stock.Err() == nil:
		d.add("cancel", "只取消查价", "keepInbox", "stop(ErrParentStop)", "收到了父级取消信号。这里并没有删除旧会话，也没有归还资源。", context.Cause(price).Error())
		d.add("finish", "再看库存", "subagent.finished", "stop(ErrParentStop)", "这里只观察两个 context。真实服务还得等子回合结算才发出 SDK 完成通知。", "price 已取消 · stock 继续")
	default:
		return errors.New("unexpected interruption")
	}
	return nil
}
