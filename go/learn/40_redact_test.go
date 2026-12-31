package learn

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"dsh-lesson/harness"
)

func Test40Effect(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want harness.Code
	}{
		{"pre", "HOOK_DENIED"}, {"post", "HOOK_BLOCKED"}, {"allow", ""}, {"cancel", "ABORTED"}, {"failed", "FS_NOT_FOUND"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "note")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			write := func() harness.ToolOutput {
				if tc.mode == "failed" {
					return harness.ToolOutput{Text: "not found", Code: "FS_NOT_FOUND"}
				}
				if err := os.WriteFile(path, []byte("draft"), 0600); err != nil {
					t.Fatal(err)
				}
				return harness.ToolOutput{Text: "ok", Meta: map[string]any{"diff": "draft"}, Path: path}
			}
			reviews := 0
			got := ReviewWrite(ctx, tc.mode == "pre", write, func(text string) string {
				reviews++
				if text == "" {
					t.Error("检查者没有收到正文")
				}
				if tc.mode == "cancel" || tc.mode == "failed" {
					cancel()
				}
				if tc.mode == "post" {
					return "check again"
				}
				return ""
			})
			data, err := os.ReadFile(path)
			if tc.mode == "pre" || tc.mode == "failed" {
				if !os.IsNotExist(err) {
					t.Fatal("意外写入")
				}
			} else if err != nil || string(data) != "draft" {
				t.Fatal("文件已提交，不得隐式回滚")
			}
			if got.Code != tc.want || reviews != 1 {
				t.Fatalf("code=%s reviews=%d", got.Code, reviews)
			}
			if got.Code != "" && (got.Meta != nil || got.Path != "") {
				t.Fatal("失败中残留写入元数据")
			}
			if tc.mode == "post" && got.Text != "check again" {
				t.Fatal("纠正意见应原样送出")
			}
			if tc.mode == "allow" && got.Meta["diff"] != "draft" {
				t.Fatal("通过时保留元数据")
			}
		})
	}
}
