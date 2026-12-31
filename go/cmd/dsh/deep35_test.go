package main

import "testing"

func TestDeep35StepIsTheBoundary(t *testing.T) {
	event := func(kind string, body any) sdkEvent {
		e, err := newSDKEvent(1, kind, body)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	for _, cut := range []string{"claimed", "opened", "partial", "recorded", "false-complete"} {
		t.Run(cut, func(t *testing.T) {
			s := &sdkSession{timeline: &sdkTimeline{native: true}}
			p := sdkProjection{session: s, open: sdkOpenTurn{turn: 1, step: 1}}
			for _, text := range []string{"a", "b"} {
				job, err := childMessage(map[string]any{"kind": "agent-message", "form": "relay", "senderSessionId": "lead"}, text)
				if err != nil {
					t.Fatal(err)
				}
				s.directory.notices = append(s.directory.notices, job.message)
			}
			ids := s.directory.notices
			if err := p.spliceNotices(nextStepSplice(0, 2)); err != nil {
				t.Fatal(err)
			}
			if cut != "claimed" {
				step := sdkStepBoundary{Turn: 1, Step: 2}
				if err := p.lifecycle(event("step/start", step)); err != nil {
					t.Fatal(err)
				}
				count := map[string]int{"partial": 1, "recorded": 2}[cut]
				for _, m := range ids[:count] {
					if err := p.addContext(event("user/message", m)); err != nil {
						t.Fatal(err)
					}
				}
				if err := p.lifecycle(event("step/end", step)); err != nil {
					t.Fatal("中断时可以收口，但不能凭空补造内容", err)
				}
			}
			reason := "interrupted"
			if cut == "false-complete" {
				reason = "completed"
			}
			err := p.lifecycle(event("turn/end", map[string]any{"turn": 1, "reason": map[string]string{"kind": reason}}))
			if cut == "false-complete" {
				if err == nil {
					t.Error("输入不完整不能标成正常完成")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cut == "claimed" {
				if !p.interrupted.matches(ids) {
					t.Fatal("第二步未开始，两个 ID 都要按序归还")
				}
			} else if len(p.interrupted) != 0 {
				t.Fatal("已开步不再自动归还")
			}
		})
	}
}
