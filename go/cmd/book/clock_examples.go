package main

import (
	"dsh-lesson/learn"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (d *example) clockExample(mode, raw string) error {
	modes := map[string][]string{
		"toolclock": {"budget", "caller", "off", "cleaning", "quick"},
		"ticks":     {"idle", "end", "early", "none"},
		"burst":     {"debounce", "both", "first", "end"},
	}[d.Sample]
	if mode == "" && len(modes) > 0 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return errors.New("unknown clock mode")
	}
	switch d.Sample {
	case "toolclock":
		n := -1
		if mode == "caller" {
			n = 15
		}
		if mode == "cleaning" {
			n = 27
		}
		if raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 0 || value > 81 {
				return errors.New("invalid cancellation time")
			}
			n = value
			if n == 81 {
				n = -1
			}
		}
		d.toolclockExample(mode, n)
	case "ticks":
		d.ticksExample(mode)
	case "burst":
		d.burstExample(mode)
	}
	return nil
}

func (d *example) toolclockExample(mode string, cancel int) {
	on, done := mode != "off", 80
	if mode == "quick" {
		done = 12
	}
	d.Input = fmt.Sprintf("工具需 %d ms · 预算 25 ms · 清理 7 ms", done)
	d.add("install", "预算由谁执行", "timeoutMs", "policy && budget > 0", "同一工具可挂在不同宿主上。工具的声明只有在超时策略参与执行时才开始计时。", fmt.Sprintf("装入策略 %t", on))
	kind, at := learn.DeadlineResult(on, 25, done, cancel, 7)
	first := at
	if kind != "OK" {
		first -= 7
	}
	d.add("cause", "记住先到的事件", "deadline", "cancel >= 0 && cancel < at", "父级撤销和本次到期竞争。收尾时发生的另一次撤销不能覆盖最先发生的原因。", fmt.Sprintf("第 %d 毫秒确定结果", first))
	d.add("drain", "执行者收好资源再返回", "toolTimeoutResult", "return result, at", "停止请求和可交付时刻分开。需要清理时继续等七毫秒，正常完成时直接交出结果。", fmt.Sprintf("%s · %d ms", kind, at))
}
func (d *example) ticksExample(mode string) {
	times := []int{32, 32}
	end := 55
	if mode == "early" {
		times = []int{2, 3}
	}
	if mode == "end" {
		end = 45
	}
	if mode == "none" {
		end = 36
	}
	d.Input = fmt.Sprintf("到达 %v · 每 10 ms · %d ms 关闭", times, end)
	d.add("idle", "先跳过没有读者的节拍", "nextTasks", "if arrivals[next] > tick", "只要还没有人开始等待，过去的每一声节拍都会消失。不能用它们立刻满足后来的人。", fmt.Sprintf("错过 %d 次", times[0]/10))
	got := learn.DistributeTicks(times, 10, end)
	mark := "result[next] = tick"
	if got[0] < 0 {
		mark = "tick < closeAt"
	}
	d.add("order", "一次只唤醒队首", "nextTasks", mark, "即使两名读者同一时刻到来，也按登记顺序在两个不同的节拍交付。", fmt.Sprintf("首项 %d", got[0]))
	d.add("dispose", "决定剩余读者的终点", "done", "return result", "输出位置与输入一一对应。关闭前没有得到节拍的读者以负一表示，实际服务会给出结束原因。", fmt.Sprintf("交付 %v", got))
}
func (d *example) burstExample(mode string) {
	limit := 20
	if mode == "end" {
		mode = "debounce"
		limit = 8
	}
	changes := []learn.UpdateAt{{At: 0, Value: "A"}, {At: 3, Value: "B"}, {At: 6, Value: "C"}}
	d.Input = fmt.Sprintf("0 A · 3 B · 6 C · 窗口 10 ms · %d ms 关闭", limit)
	d.add("cancel", "新值可以替换旧候选", "_schedule", "for _, u := range updates", "每次输入都先确认上一份候选是否已经送出。还在等待的候选才可以被替换。", "输入 A → B → C")
	anchor, ref, why := "if mode == \"both\"", "throttle", "首项已发送，窗口从 0 算到 10"
	if mode == "debounce" {
		anchor, ref, why = "pending = &UpdateAt{u.At + delay", "debounce", "每次重等，最后从 6 算到 16"
	}
	d.add("choose", "找到时间窗口的起点", ref, anchor, "防抖从最后一次到达开始算，节流从上次实际发送开始算。仅首项模式还会舍弃尾项。", why)
	var rows []string
	for _, v := range learn.DeliverBurst(changes, mode, 10, limit) {
		rows = append(rows, fmt.Sprintf("%d ms %s", v.At, v.Value))
	}
	if len(rows) == 0 {
		rows = []string{"没有发出"}
	}
	d.add("finish", "提前关闭会撤销候选", "_schedule", "pending.At < closeAt", "比较关闭时间和原计划的发送时间。作用域已经结束，就不能再向旧的会话投递更新。", strings.Join(rows, " · "))
}
