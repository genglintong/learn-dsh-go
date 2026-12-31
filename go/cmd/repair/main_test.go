package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"dsh-lesson/harness"
)

// Exercise the real -live command and provider over loopback. Nothing is sent
// off-machine. In particular the simulated server never receives a user key.
func TestLiveRepairLoopback(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "repair")
	if err := exec.CommandContext(t.Context(), "go", "build", "-o", exe, ".").Run(); err != nil {
		t.Fatal(err)
	}
	calls := []struct{ name, args, observation string }{
		{"read", `{"file_path":"price.go"}`, ""},
		{"edit", `{"file_path":"price.go","old_string":"q + 7","new_string":"q * 7"}`, "q + 7"},
		{"read", `{"file_path":"price.go"}`, "updated successfully"},
		{"", "", "q * 7"},
	}
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(count.Add(1)) - 1
		var req struct {
			Thinking json.RawMessage
			Model    string
			Stream   bool
			Tools    []harness.ToolDefinition
			Messages []harness.Message
		}
		if n >= len(calls) || r.URL.Path != "/chat/completions" || r.Method != "POST" ||
			json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Tools) != 2 || req.Model != "exercise" || !req.Stream || req.Thinking != nil || len(req.Messages) != 1+2*n {
			t.Errorf("unexpected request shape on round %d", n+1)
			w.WriteHeader(400)
			return
		}
		for _, tdef := range req.Tools {
			if name := tdef.Function.Name; name != "read" && name != "edit" {
				t.Error("unexpected tool exposed")
			}
		}
		step := calls[n]
		last := req.Messages[len(req.Messages)-1]
		if n > 0 && (last.Role != "tool" || last.ToolCallID != fmt.Sprint("demo-", n) || !strings.Contains(last.Content, step.observation)) {
			t.Errorf("missing observation on round %d", n+1)
		}
		delta := map[string]any{"content": "done"}
		if step.name != "" {
			delta = map[string]any{"tool_calls": []any{map[string]any{
				"index": 0, "id": fmt.Sprint("demo-", n+1), "type": "function",
				"function": map[string]string{"name": step.name, "arguments": step.args},
			}}}
		}
		event, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": delta}}})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", event)
	}))
	defer srv.Close()
	run := func(config ...string) ([]byte, error) {
		cmd := exec.CommandContext(t.Context(), exe, "-live")
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}, config...)
		return cmd.CombinedOutput()
	}
	if _, err := run(); err == nil {
		t.Fatal("live mode must require explicit configuration")
	}
	output, err := run("DSH_BASE_URL="+srv.URL, "DSH_MODEL=exercise", "DEEPSEEK_API_KEY=loopback-placeholder")
	if err != nil || count.Load() != 4 || !bytes.Contains(output, []byte("PASS")) || bytes.Contains(output, []byte("loopback-placeholder")) {
		t.Fatalf("repair -live: rounds %d, err %v", count.Load(), err)
	}
}
