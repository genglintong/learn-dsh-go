package main

import (
	"bytes"
	"dsh-lesson/harness"
	"encoding/json"
	"testing"
)

func TestControllerCut(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kinds []string
		want  int
	}{
		{"none", nil, -1},
		{"only input", []string{"agent/inbox/spliced", "turn/start"}, -1},
		{"last end", []string{"turn/start", "turn/end"}, 1},
		{"standalone", []string{"turn/end", "workspace-root/change", "title"}, 2},
		{"no new inbox", []string{"turn/end", "workspace-root/change", "agent/inbox/spliced", "title"}, 1},
		{"no new user", []string{"turn/end", "user/message", "title"}, 0},
		{"open turn", []string{"turn/end", "turn/start", "step/start"}, 0},
		{"later closed turn", []string{"turn/end", "turn/start", "user/message", "turn/end", "title"}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var raw bytes.Buffer
			raw.WriteString("{}\n")
			for i, kind := range tc.kinds {
				row := map[string]any{"seq": i, "type": kind}
				if kind == "user/message" {
					row["surfaceOp"] = "append"
				}
				if err := json.NewEncoder(&raw).Encode(row); err != nil {
					t.Fatal(err)
				}
			}
			got, err := controllerCut(raw.Bytes(), nil)
			if tc.want < 0 {
				if err != harness.Code("session/fork-unavailable") {
					t.Fatal("without a closed turn the default cut is unavailable")
				}
			} else if got != tc.want || err != nil {
				t.Fatalf("got %d %v, want %d", got, err, tc.want)
			}
			for i := range tc.kinds {
				if got, err = controllerCut(raw.Bytes(), &i); got != i || err != nil {
					t.Fatalf("explicit cut %d, got %d %v", i, got, err)
				}
			}
			past := len(tc.kinds)
			if _, err = controllerCut(raw.Bytes(), &past); err != harness.Code("session/fork-unavailable") {
				t.Fatal("past end")
			}
		})
	}
}
