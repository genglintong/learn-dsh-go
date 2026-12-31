package learn

import "testing"

func Test85WhoDelivers(t *testing.T) {
	for _, v := range []struct {
		c      Completion
		want   string
		inline bool
	}{
		{Completion{Waiting: true, Idle: true}, "result", false},
		{Completion{KilledByTool: true, Idle: true}, "result", false},
		{Completion{Idle: true, Notice: "ok甲", InlineBytes: 4}, "next-turn", false},
		{Completion{Idle: true, Notice: "ok甲", InlineBytes: 5}, "next-turn", true},
		{Completion{Idle: true, Limit: 1, Spent: 1}, "next-step", false},
		{Completion{Quiet: true, Idle: true}, "next-step", false},
		{Completion{Idle: false, Notice: "ok", InlineBytes: 2}, "next-step", true},
	} {
		route, inline := RouteCompletion(v.c)
		if route != v.want || inline != v.inline {
			t.Errorf("输入 %+v，期望 %s %t，得到 %s %t", v.c, v.want, v.inline, route, inline)
		}
	}
}
