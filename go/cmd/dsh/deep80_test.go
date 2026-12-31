package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
)

// Two SDK processes, one root and an independently running child.
func TestDeep80SharedOwner(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	var verified atomic.Int32
	model := func(_ context.Context, in scriptInput) scriptBlock {
		update := func(id, action string, revision int) scriptBlock {
			return scriptCall(id, "team_task_update", map[string]any{"task_id": "task-1", "expected_revision": revision, "action": action})
		}
		verify := func(id, status, owner string, revision int) bool {
			b, ok := in.result(id)
			if !ok {
				return false
			}
			var item struct {
				Owner, Status string
				Revision      int
			}
			if b.IsError || len(b.Content) != 1 || json.Unmarshal([]byte(b.Content[0].Text), &item) != nil || item.Owner != owner || item.Status != status || item.Revision != revision {
				t.Errorf("%s 应该返回 %s、%s、v%d", id, owner, status, revision)
				return false
			}
			t.Logf("%s → v%d %s %s", id, revision, status, owner)
			verified.Add(1)
			return true
		}
		switch {
		case in.has("open-board"):
			return scriptCall("create", "team_task_create", map[string]any{"subject": "price", "description": "check Total(3)"})
		case verify("create", "pending", "", 1):
			return scriptCall("start", "subagent", map[string]any{"name": "price", "description": "check price", "prompt": "take-first"})
		case in.has("take-first"):
			return update("own", "claim", 1)
		case verify("own", "in_progress", "price", 2):
			return scriptAnswer("taken")
		case in.has("resume-board"):
			return scriptCall("lookup", "team_task_get", map[string]any{"task_id": "task-1"})
		case verify("lookup", "in_progress", "price", 2):
			return update("old", "complete", 1)
		}
		if err, ok := in.result("old"); ok {
			if !err.IsError || len(err.Content) == 0 || !strings.Contains(err.Content[0].Text, "current revision is 2") {
				t.Error("旧版本必须先失败")
			}
			return update("correct", "complete", 2)
		}
		verify("correct", "completed", "price", 3)
		return scriptAnswer("done")
	}
	runIsolatedSDK(t, cwd, home, "team", model, func(s localScenario) { s.ask("open-board") })
	runIsolatedSDK(t, cwd, home, "team", model, func(s localScenario) {
		s.call("session/resume", map[string]string{"sessionId": "desk"})
		s.ask("resume-board")
	})
	if verified.Load() != 4 {
		t.Fatalf("预期创建、子任务认领、重开查询和完成，实际验证 %d 次", verified.Load())
	}
}
