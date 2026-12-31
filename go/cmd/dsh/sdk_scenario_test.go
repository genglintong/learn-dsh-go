package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"dsh-lesson/learn"
)

// Run the package under test, including any -overlay edits, in a real stdio
// child. Its only model is the loopback server below.
func TestSDKLocalProcess(t *testing.T) {
	if os.Getenv("DSH_SCENARIO") == "loopback" {
		patch := os.Getenv("DSH_SCENARIO_PATCH")
		profile := "sdk-minimal"
		if filepath.Base(patch) == "commands.patch.yml" || filepath.Base(patch) == "plugin-counter.patch.yml" || filepath.Base(patch) == "plugin-tools.patch.yml" {
			profile = "lesson-controller"
		}
		os.Exit(cli([]string{"--profile", profile, "--patch", patch}))
	}
}

type scriptBlock struct {
	Type    string         `json:"type"`
	Text    string         `json:"text,omitempty"`
	ID      string         `json:"id,omitempty"`
	Name    string         `json:"name,omitempty"`
	Input   map[string]any `json:"input,omitempty"`
	CallID  string         `json:"tool_use_id,omitempty"`
	Content []scriptBlock  `json:"content,omitempty"`
	IsError bool           `json:"is_error,omitempty"`
}

type scriptInput []scriptBlock

func (in scriptInput) has(text string) bool {
	for _, block := range in {
		if block.Type == "text" && block.Text == text {
			return true
		}
	}
	return false
}

func (in scriptInput) result(id string) (scriptBlock, bool) {
	for _, block := range in {
		if block.Type == "tool_result" && block.CallID == id {
			return block, true
		}
	}
	return scriptBlock{}, false
}

func scriptCall(id, name string, input map[string]any) scriptBlock {
	return scriptBlock{Type: "tool_use", ID: id, Name: name, Input: input}
}
func scriptAnswer(text string) scriptBlock { return scriptBlock{Type: "text", Text: text} }

func sendScript(w http.ResponseWriter, block scriptBlock) {
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(kind string, fields map[string]any) {
		fields["type"] = kind
		data, _ := json.Marshal(fields)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data)
	}
	event("message_start", map[string]any{"message": map[string]any{"id": "fixture", "model": "fixture-model", "content": []string{}, "usage": map[string]int{"input_tokens": 1}}})
	stop := "tool_use"
	var start any = block
	if block.Type == "text" {
		start = map[string]string{"type": "text", "text": ""}
		stop = "end_turn"
	}
	if block.Type == "tool_use" && len(block.Input) == 0 {
		start = map[string]any{"type": "tool_use", "name": block.Name, "id": block.ID, "input": map[string]any{}}
	}
	event("content_block_start", map[string]any{"index": 0, "content_block": start})
	if block.Type == "text" {
		event("content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": block.Text}})
	}
	event("content_block_stop", map[string]any{"index": 0})
	event("message_delta", map[string]any{"delta": map[string]string{"stop_reason": stop}, "usage": map[string]int{"output_tokens": 1}})
	event("message_stop", map[string]any{})
}

type localScenario struct {
	kill   func()
	client *learn.Client
	t      *testing.T
}

func (s localScenario) call(method string, params any) {
	s.t.Helper()
	if _, err := s.client.Call(method, params); err != nil {
		s.t.Fatalf("%s 未完成，%v", method, err)
	}
}

func (s localScenario) ask(text string) {
	s.t.Helper()
	s.call("session/prompt", map[string]any{"sessionId": "desk", "contentBlocks": []map[string]string{{"type": "text", "text": text}}})
	s.call("session/wait", map[string]string{"sessionId": "desk"})
}

func runLocalScenario(t *testing.T, workspace, fixture string, model func(context.Context, scriptInput) scriptBlock, drive func(localScenario)) {
	t.Helper()
	runIsolatedSDK(t, workspace, t.TempDir(), fixture, model, drive)
}

// A new process can reuse only the explicit test home, never a client's
// in-memory state. A stopped child is always reaped before we return.
func runIsolatedSDK(t *testing.T, workspace, root, fixture string, model func(context.Context, scriptInput) scriptBlock, drive func(localScenario)) {
	t.Helper()
	// The scenario budget measures the SDK, not first-use platform
	// checks of a freshly installed binary. Verify that same binary first.
	var rg string
	if fixture == "search" || filepath.Base(fixture) == "spill.patch.yml" {
		rg = searchTestProgram(t)
		check := exec.CommandContext(t.Context(), rg, "--version")
		check.Env = []string{"LC_ALL=C"}
		check.Dir = workspace
		start := time.Now()
		if err := check.Run(); err != nil {
			t.Fatal("搜索程序无法启动")
		}
		t.Logf("搜索程序预检 %s", time.Since(start).Round(time.Millisecond))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string
				Content scriptInput
			}
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body); err != nil || len(body.Messages) == 0 {
			t.Error("回环服务没有读到 Messages 请求")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		last := body.Messages[len(body.Messages)-1]
		if last.Role != "user" {
			t.Errorf("最后一条消息期望 user，得到 %s", last.Role)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		block := model(r.Context(), last.Content)
		if r.Context().Err() == nil {
			sendScript(w, block)
		}
	}))
	defer server.Close()
	defer cancel()
	patch := fixture
	if !filepath.IsAbs(patch) {
		var err error
		patch, err = filepath.Abs("../../../examples/" + fixture + ".patch.yml")
		if err != nil {
			t.Fatal(err)
		}
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, "-test.run=^TestSDKLocalProcess$")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "DSH_SCENARIO=loopback", "DSH_SCENARIO_PATCH=" + patch, "DSH_HOME=" + root, "HOME=" + root, "DEEPSEEK_API_KEY=synthetic-fixture", "DEEPSEEK_BASE_URL=" + server.URL}
	if filepath.Base(patch) == "plugin-counter.patch.yml" || filepath.Base(patch) == "plugin-tools.patch.yml" {
		if filepath.Base(patch) == "plugin-tools.patch.yml" {
			cmd.Env = append(cmd.Env, "DSH_LESSON_PLUGIN_TOOL=1")
		}
		cmd.Env = append(cmd.Env, "DSH_LESSON_PLUGINS=1", "DSH_LESSON_PROFILE_DIR="+filepath.Join(root, "profile"))
	}
	// A race-instrumented SDK subprocess otherwise sleeps for a second
	// after shutdown. Wait for its real cleanup and race report within the
	// same ten-second deadline, without the detector's artificial exit pause.
	cmd.Env = append(cmd.Env, "GORACE=atexit_sleep_ms=0")
	// The repair fixture deliberately includes a conflicting external write,
	// a second observation, and a final answer. Keep the default 4 elsewhere.
	if fixture == "files" {
		cmd.Env = append(cmd.Env, "DSH_MAX_ROUNDS=7")
	}
	if rg != "" {
		cmd.Env = append(cmd.Env, "DSH_MAX_ROUNDS=7", "DSH_RG_PATH="+rg, "TMPDIR="+root)
	}

	cmd.Dir = workspace
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	killed := false
	defer func() {
		if t.Failed() {
			cancel()
		}
		_ = in.Close()
		if err := cmd.Wait(); err != nil && !killed && !t.Failed() {
			t.Fatalf("SDK 退出异常，%v", err)
		}
	}()
	s := localScenario{client: learn.Connect(out, in), t: t, kill: func() {
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		killed = true
	}}
	s.call("initialize", map[string]string{"cwd": workspace, "provider": "deepseek-official", "model": "deepseek-v4-pro"})
	drive(s)
	if !killed {
		s.call("shutdown", struct{}{})
	}
}
