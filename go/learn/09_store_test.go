package learn

import (
	"dsh-lesson/harness"
	"errors"
	"testing"
)

func Test09Store(t *testing.T) {
	root := t.TempDir()
	first, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.Run(t.Context(), "remember 7", ""); err != nil {
		t.Fatal(err)
	}
	second, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	result, err := second.Run(t.Context(), "recall", "")
	if err != nil || result.Text != "recall: 7" {
		t.Fatalf("新 App 丢失记忆，检查 journal 根目录，错误 %v", err)
	}
	other, err := second.Run(t.Context(), "recall", "other")
	if err != nil || other.Text != "recall: (empty)" {
		t.Fatal("同目录的不同会话不能互相读取历史")
	}
	records, err := second.Replay("demo")
	if err != nil || len(records) != 2 || len(records[1].Messages) != 2 {
		t.Fatal("每次只写新增消息")
	}
	err = first.Journal.Commit("demo", records[0])
	if !errors.Is(err, harness.Code("session_conflict")) {
		t.Fatalf("不应覆盖已发布版本，实际 %v", err)
	}
	t.Log("两个全新 App，共用一个目录 → 两次提交，重复发布被拒绝")
}
