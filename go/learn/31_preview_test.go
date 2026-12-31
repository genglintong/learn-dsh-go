package learn

import (
	"maps"
	"slices"
	"testing"
)

func Test31Preflight(t *testing.T) {
	files := map[string]string{"old": "keep"}
	ops := []FileOp{{Kind: "add", Path: "new", New: "x\nx"}, {Kind: "update", Path: "new", Old: "x", New: "y", End: true}, {Kind: "delete", Path: "old"}}
	ready, problems := Preview(files, ops)
	if len(problems) > 0 || len(ready) != 3 || ready[1].Before != "x\nx" || ready[1].After != "x\ny" {
		t.Fatalf("第二项应看到第一项的草稿，实际 %v 和 %v", ready, problems)
	}
	ops = append(ops, FileOp{Kind: "delete", Path: "old"}, FileOp{Kind: "update", Path: "new", Old: "absent", New: "wrong"})
	ready, problems = Preview(files, ops)
	want := []Rejection{{4, "old", "FS_NOT_FOUND"}, {5, "new", "FS_PATCH_MISMATCH"}}
	if ready != nil || !slices.Equal(problems, want) {
		t.Fatalf("有错误时不能交付部分计划，希望 %v，实际 %v 和 %v", want, ready, problems)
	}
	if !maps.Equal(files, map[string]string{"old": "keep"}) {
		t.Fatal("预检污染了原始数据")
	}
}
