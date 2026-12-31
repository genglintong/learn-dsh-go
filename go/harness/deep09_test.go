package harness

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep09SingleWinner(t *testing.T) {
	j := Journal{Root: t.TempDir()}
	input := Record{Version: 1, Revision: 1,
		Events:   []Event{{Seq: 1, Type: "turn.started"}, {Seq: 2, Type: "turn.completed"}},
		Messages: []Message{{Role: "user", Content: "sample"}, {Role: "assistant", Content: "first"}}, Text: "first",
	}
	if err := j.Commit("demo", Record{}); !errors.Is(err, Code("session_corrupt")) {
		t.Errorf("写入前必须校验记录，实际 %v", err)
	}
	if err := j.Commit("bad/session", input); !errors.Is(err, Code("invalid_session")) {
		t.Errorf("校验会话名，实际 %v", err)
	}
	start := make(chan struct{})
	type receipt struct {
		text string
		err  error
	}
	done := make(chan receipt, 2)
	for _, answer := range []string{"first", "second"} {
		r := input
		r.Messages = append([]Message(nil), input.Messages...)
		r.Messages[1].Content = answer
		r.Text = answer
		go func() { <-start; done <- receipt{answer, j.Commit("demo", r)} }()
	}
	close(start)
	var winner string
	var conflicts int
	for range 2 {
		r := <-done
		switch {
		case r.err == nil:
			winner = r.text
		case errors.Is(r.err, Code("session_conflict")):
			conflicts++
		default:
			t.Fatalf("提交错误 %v", r.err)
		}
	}
	if winner == "" || conflicts != 1 {
		t.Fatalf("同一 revision 要有且只有一个提交成功，冲突数 %d", conflicts)
	}
	got, err := j.Load("demo")
	if err != nil || len(got) != 1 || got[0].Text != winner {
		t.Fatalf("重启后必须只看到赢家，记录数 %d，错误 %v", len(got), err)
	}
	entries, err := os.ReadDir(filepath.Join(j.Root, "demo"))
	if err != nil || len(entries) != 1 || entries[0].Name() != recordName(1) {
		t.Fatal("两个写入者都必须清理临时文件")
	}
}
