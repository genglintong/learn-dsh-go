package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeep74RecoverTwoClocks(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "price.go"), []byte("X\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	model := func(_ context.Context, in scriptInput) scriptBlock {
		n := count.Add(1)
		var order []string
		for _, b := range in {
			switch {
			case b.Type == "tool_result":
				order = append(order, b.CallID)
			case strings.Contains(b.Text, "Current todo list:"):
				if !strings.Contains(b.Text, `1. [pending] "check"`) {
					t.Error("清单内容不对")
				}
				order = append(order, "todo")
			case strings.Contains(b.Text, "repeating the exact"):
				order = append(order, "repeat")
			case strings.Contains(b.Text, "Repeated tool call detected"):
				order = append(order, "detail")
			}
		}
		if n > 7 {
			t.Error("多余的请求")
			return scriptAnswer("stop")
		}
		want := []string{"", "plan", "a", "b,repeat,todo", "", "c,todo", "d,repeat"}[n-1]
		t.Logf("请求 %d，新增的结果和提醒 %v", n, order)
		if strings.Join(order, ",") != want {
			t.Errorf("want %q", want)
		}
		switch n {
		case 1:
			return scriptCall("plan", "todo_write", map[string]any{"todos": []any{map[string]string{"content": " check ", "status": "pending"}}})
		case 2, 3, 5, 6:
			return scriptCall(map[int32]string{2: "a", 3: "b", 5: "c", 6: "d"}[n], "read", map[string]any{"file_path": "price.go"})
		}
		return scriptAnswer("done")
	}
	runIsolatedSDK(t, cwd, home, "todo", model, func(s localScenario) { s.ask("check") })
	runIsolatedSDK(t, cwd, home, "todo", model, func(s localScenario) {
		s.call("session/resume", map[string]string{"sessionId": "desk"})
		s.ask("continue")
	})
	if count.Load() != 7 {
		t.Fatalf("应只有七次模型请求，实际 %d", count.Load())
	}
}
