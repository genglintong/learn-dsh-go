package learn

import (
	"bytes"
	"context"
	"dsh-lesson/harness"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func Test18Fork(t *testing.T) {
	bytes, err := os.ReadFile("../../tests/fixtures/fork.json")
	if err != nil {
		t.Fatal(err)
	}
	var sample struct {
		Events   []json.RawMessage `json:"events"`
		Boundary int               `json:"boundary"`
	}
	if err = json.Unmarshal(bytes, &sample); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		cut  int
		want []Missing
	}{
		{1, nil},
		{2, []Missing{{"a", "TOOL_NOT_STARTED"}, {"b", "TOOL_NOT_STARTED"}, {"c", "TOOL_NOT_STARTED"}}},
		{4, []Missing{{"a", "TOOL_OUTCOME_UNKNOWN"}, {"b", "TOOL_OUTCOME_UNKNOWN"}, {"c", "TOOL_NOT_STARTED"}}},
		{5, []Missing{{"b", "TOOL_OUTCOME_UNKNOWN"}, {"c", "TOOL_NOT_STARTED"}}},
		{7, nil},
	}
	for _, tc := range cases {
		sample.Boundary = tc.cut
		raw, err := json.Marshal(sample)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ReviewFork(raw)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("切点 %d：应补 %v，实际 %v，错误 %v", tc.cut, tc.want, got, err)
		}
	}
	if _, err := ReviewFork([]byte(`{"events":[],"boundary":0}`)); !errors.Is(err, harness.Code("INVALID_BOUNDARY")) {
		t.Fatal("空历史没有第 0 条事件")
	}
	t.Log("切在 4：a、b 结果未知，c 没有开始证据。切在 5：a 已有结果")
}

// End-to-end Go lab. All processes use the same disposable native session root.
// Never print the session records. Only the synthetic observation is logged.
func Test18NativeFork(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "dsh")
	if err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/dsh").Run(); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) *exec.Cmd {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = root
		cmd.Env = []string{"DSH_HOME=" + root, "HOME=" + root, "DSH_PROFILE=default"}
		return cmd
	}
	converse := func(session string, resume bool, prompts ...string) {
		cmd := run("--profile", "sdk-minimal")
		send, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		receive, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = send.Close()
			if err := cmd.Wait(); err != nil {
				t.Errorf("SDK 退出 %v", err)
			}
		}()
		c := Connect(receive, send)
		call := func(method string, data any) {
			if _, err := c.Call(method, data); err != nil {
				t.Fatal(method, err)
			}
		}
		call("initialize", map[string]string{"cwd": root, "provider": "scripted", "model": "fixture"})
		scope := map[string]string{"sessionId": session}
		if resume {
			call("session/resume", scope)
		}
		for _, p := range prompts {
			call("session/prompt", map[string]any{"sessionId": session, "contentBlocks": []map[string]string{{"type": "text", "text": p}}})
			call("session/wait", scope)
		}
		call("shutdown", struct{}{})
	}
	converse("parent", false, "remember 7", "report 3", "remember 9")
	log := func(id string) []byte {
		paths, err := filepath.Glob(filepath.Join(root, "sessions", "*", id, "session.v4.jsonl"))
		if err != nil || len(paths) != 1 {
			t.Fatalf("需要唯一的原生 V4 日志，找到 %d", len(paths))
		}
		body, err := os.ReadFile(paths[0])
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	before := log("parent")
	rows := bytes.Split(bytes.TrimSuffix(before, []byte{'\n'}), []byte{'\n'})[1:]
	seq := -1
	for i, line := range rows {
		var row struct{ Type string }
		if json.Unmarshal(line, &row) != nil {
			t.Fatal("损坏的行")
		}
		if row.Type == "tool/call" {
			seq = i
			break
		}
	}
	if seq < 0 {
		t.Fatal("缺少调用开始事件")
	}
	events := bytes.Join(rows, []byte{','})
	input := fmt.Appendf(nil, `{"boundary":%d,"events":[%s]}`, seq, events)
	missing, err := ReviewFork(input)
	if err != nil || len(missing) != 2 || missing[0].Code != "TOOL_OUTCOME_UNKNOWN" || missing[1].Code != "TOOL_NOT_STARTED" {
		t.Fatalf("切点 %d 应有一项未知、一项未见开始，实际 %d 项，错误 %v", seq, len(missing), err)
	}
	t.Logf("父会话记住 7 → 工具调用 #%d → 后来改记 9", seq)
	stdout, err := run("fork", "parent", "child", strconv.Itoa(seq)).Output()
	var receipt struct{ InheritedEventCount, EventCount int }
	if err != nil || json.Unmarshal(stdout, &receipt) != nil || receipt.InheritedEventCount != seq+1 || receipt.EventCount != seq+6 {
		t.Fatalf("继承与补写数量不正确，得到 %+v，错误 %v", receipt, err)
	}
	t.Logf("继承 %d 条，另补边界、两个工具结果、步骤和回合终点", receipt.InheritedEventCount)
	converse("child", true, "recall")
	child := bytes.Split(bytes.TrimSuffix(log("child"), []byte{'\n'}), []byte{'\n'})
	var answer string
	for _, line := range child[1+receipt.EventCount:] {
		var row struct {
			Type string
			Data struct {
				Message struct{ Content []struct{ Text string } }
			}
		}
		if json.Unmarshal(line, &row) != nil {
			t.Fatal("无法解析子会话")
		}
		if row.Type == "tool/call" {
			t.Fatal("恢复不应重跑工具")
		}
		if row.Type == "assistant/message" && len(row.Data.Message.Content) > 0 {
			answer = row.Data.Message.Content[0].Text
		}
	}
	if answer != "recall: 7" || !bytes.Equal(log("parent"), before) {
		t.Fatal("子会话不应读到切点后的 9，父会话必须字节不变")
	}
	t.Log("子会话回答 7，未重跑工具，父会话字节不变")
}

// The controller sees an open session. A change of working directory
// deliberately creates two standalone events right after a completed turn.
func Test18Controller(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "next")
	if err = os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "dsh")
	if err = exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/dsh").Run(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--profile", "lesson-controller")
	cmd.Env = []string{"DSH_HOME=" + root, "HOME=" + root, "DSH_PROFILE=default"}
	cmd.Dir = root
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("子进程退出 %v", err)
		}
	}()
	client := Connect(out, in)
	call := func(method string, args any) json.RawMessage {
		t.Helper()
		response, err := client.Call(method, args)
		if err != nil {
			t.Fatal(method, err)
		}
		return response
	}
	call("initialize", map[string]string{"cwd": root, "provider": "scripted", "model": "fixture"})
	scope := map[string]string{"sessionId": "source"}
	call("session/prompt", map[string]any{"sessionId": "source", "contentBlocks": []map[string]string{{"type": "text", "text": "report 3"}}})
	call("session/wait", scope)
	call("session/working-directory/set", map[string]string{"sessionId": "source", "path": nested})
	type row struct {
		Type, Origin, ParentSession string
		Seq                         int
	}
	read := func(id string) []row {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(root, "sessions", "*", id, "session.v4.jsonl"))
		if err != nil || len(files) != 1 {
			t.Fatal("没有找到唯一的会话文件")
		}
		raw, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		var rows []row
		for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}) {
			var r row
			if json.Unmarshal(line, &r) != nil {
				t.Fatal("无效日志行")
			}
			rows = append(rows, r)
		}
		return rows
	}
	parent := read("source")
	n := len(parent)
	if n < 4 || parent[n-2].Type != "workspace-root/change" || parent[n-1].Type != "agent/inbox/spliced" {
		t.Fatal("缺少换目录和下一轮的输入")
	}
	branch := func(params map[string]any) []row {
		t.Helper()
		var result struct{ SessionID string }
		if json.Unmarshal(call("session/fork", params), &result) != nil || result.SessionID == "" {
			t.Fatal("没有分支收据")
		}
		return read(result.SessionID)
	}
	normal := branch(map[string]any{"sessionId": "source"})
	side := branch(map[string]any{"sessionId": "source", "atSeq": parent[n-1].Seq, "origin": "side"})
	for i, child := range [][]row{normal, side} {
		want := n - 1 + i // one header, then the included event prefix
		if len(child) != want+1 || child[want].Type != "session/end-seed" || !slices.Equal(child[1:want], parent[1:want]) {
			t.Fatal("默认分支应在下一笔输入前停下，显式切点应包含该事件")
		}
	}
	if normal[0].ParentSession != "" || normal[0].Origin != "" || side[0].ParentSession != "source" || side[0].Origin != "side" {
		t.Fatal("普通分支与旁支的来源信息不对")
	}
	if !slices.Equal(read("source"), parent) {
		t.Fatal("分支不能改变父会话")
	}
	t.Logf("默认继承到 #%d 目录变化，显式继承到 #%d 收件箱变化。旁支记录父会话", parent[n-2].Seq, parent[n-1].Seq)
	call("shutdown", struct{}{})
}
