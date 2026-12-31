package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep31Simulate(t *testing.T) {
	cwd := projectTempDir(t)
	observed := &Observations{}
	p := newPlan(Access{CWD: cwd}, observed)
	a, b := filepath.Join(cwd, "a"), filepath.Join(cwd, "nested", "b")
	perform := func(op operation, want string) {
		t.Helper()
		_, out := p.simulate(op)
		if string(out.Code) != want {
			t.Fatalf("希望 %s，实际 %s：%s", want, out.Code, out.Text)
		}
		if entries, err := os.ReadDir(cwd); err != nil || len(entries) != 0 {
			t.Fatal("预检不能产生文件或目录")
		}
		for _, path := range []string{a, b} {
			if _, known := observed.get(path); known {
				t.Fatal("预检不能替模型产生已读记录")
			}
		}
	}
	perform(operation{kind: "add", path: a, added: []string{"a"}}, "")
	if got := p.shadow[a]; !got.present || got.text != "a\n" {
		t.Fatal("新文件必须出现在草稿里")
	}
	perform(operation{kind: "move", path: a, dest: b, hunks: []patchHunk{{old: []string{"absent"}}}}, "FS_PATCH_MISMATCH")
	if !p.shadow[a].present || p.shadow[b].present {
		t.Fatal("拒绝的移动不能改变草稿")
	}
	perform(operation{kind: "move", path: a, dest: b, hunks: []patchHunk{{old: []string{"a"}, next: []string{"after"}}}}, "")
	if p.shadow[a].present || p.shadow[b].text != "after\n" {
		t.Fatal("移动同时更新两个路径")
	}
	perform(operation{kind: "delete", path: a}, "FS_NOT_FOUND")
	perform(operation{kind: "delete", path: b}, "")
	if p.shadow[b].present {
		t.Fatal("删除后的状态应为已知不存在")
	}
	perform(operation{kind: "add", path: b, added: []string{"again"}}, "")
	if p.shadow[b].text != "again\n" {
		t.Fatal("允许重建已删除的路径")
	}
}
