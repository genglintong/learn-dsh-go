package learn

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
)

func Test32Stop(t *testing.T) {
	ops := []FileOp{{Kind: "add", Path: "blocker", New: "x"}, {Kind: "add", Path: "blocker/inside", New: "y"}, {Kind: "add", Path: "last", New: "z"}}
	ready, problems := Preview(nil, ops)
	if len(problems) > 0 || len(ready) != 3 {
		t.Fatal("先完成第 31 章，三个路径的草稿都要生成")
	}
	for _, failAt := range []int{1, 2, 4} {
		var called []string
		r := CommitFiles(ready, func(c PreparedFile) error {
			called = append(called, c.Path)
			if len(called) == failAt {
				return fs.ErrInvalid
			}
			return nil
		})
		paths := []string{"blocker", "blocker/inside", "last"}
		if !slices.Equal(called, paths[:min(3, failAt)]) || !slices.Equal(r.Done, paths[:failAt-1]) {
			t.Fatalf("实际执行顺序 %v，报告 %+v", called, r)
		}
		if failAt > 3 {
			if r.Err != nil || len(r.Skipped) != 0 || r.Failed != "" {
				t.Fatal("全部成功时不能报告失败")
			}
		} else if !errors.Is(r.Err, fs.ErrInvalid) || r.Failed != paths[failAt-1] || !slices.Equal(r.Skipped, paths[failAt:]) {
			t.Fatalf("第 %d 步失败，报告 %+v", failAt, r)
		}
	}
	ok, _ := Preview(nil, []FileOp{{Kind: "add", Path: "same", New: "x"}, {Kind: "update", Path: "same", Old: "x", New: "y"}})
	if got := CommitFiles(ok, func(PreparedFile) error { return nil }); !slices.Equal(got.Done, []string{"same", "same"}) {
		t.Fatal("不能按文件名去重")
	}
}
