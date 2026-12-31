package main

import (
	"encoding/json"
	"testing"
)

func TestReminderReadmission(t *testing.T) {
	for _, target := range []string{"next-turn", "next-step"} {
		for _, change := range []string{"same", "payload", "origin", "twice"} {
			t.Run(target+"/"+change, func(t *testing.T) {
				s := &sdkSession{}
				p := sdkProjection{session: s, admitted: map[string]bool{}}
				text := "Check the price"
				m := sdkUserMessage{ID: "msg-0123456789abcdef0123456789abcdef", Role: "user", Content: []sdkBlock{{Type: "text", Text: &text}}, Source: map[string]any{"kind": "schedule"}}
				splice := func(v sdkInboxSplice) error {
					raw, err := json.Marshal(v)
					if err != nil {
						t.Fatal(err)
					}
					return p.splice(raw)
				}
				insert := nextTurnSplice(0, 0, m)
				insert.Target = target
				if err := splice(insert); err != nil {
					t.Fatal(err)
				}
				remove := nextTurnSplice(0, 1)
				remove.Target, remove.Outcome = target, "canceled"
				if err := splice(remove); err != nil {
					t.Fatal(err)
				}
				switch change {
				case "payload":
					text = "Different price"
				case "origin":
					m.Source["kind"] = "user"
				}
				err := splice(nextTurnSplice(0, 0, m))
				if change == "payload" || change == "origin" {
					if err == nil {
						t.Fatal("replaced message was accepted")
					}
					return
				}
				if err != nil || len(s.queue) != 1 || len(s.directory.notices) != 0 {
					t.Fatalf("same message failed to return: %v", err)
				}
				if change == "twice" && splice(nextTurnSplice(1, 0, m)) == nil {
					t.Fatal("second copy entered")
				}
			})
		}
	}
}
