package instructions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep46DistinctSlots(t *testing.T) {
	root := t.TempDir()
	put := func(path, body string) {
		t.Helper()
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(".git", "repo")
	put("home/AGENTS.md", "one")
	put("other/AGENTS.md", " one\n")
	put("AGENTS.md", "one")
	put("user-global/AGENTS.md", "one")
	put("user-global/CLAUDE.md", "one ")
	homes := Homes{filepath.Join(root, "home"), filepath.Join(root, "other")}
	cwd := filepath.Join(root, "user-global")
	var r Reader
	batch, err := r.Compose(t.Context(), Defaults(), homes, cwd, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := batch.Source.Changes
	if len(got) != 3 || got[0].Scope != "user-global\x00AGENTS.md" || got[1].Scope != ".\x00AGENTS.md" || got[2].Scope != "./user-global\x00AGENTS.md" {
		t.Fatal("两个全局组只留一份，项目同名目录不能和它共用位置")
	}
	put("user-global/CLAUDE.md", "two")
	delta, err := r.Compose(t.Context(), Defaults(), homes, cwd, []Source{batch.Source}, nil)
	if err != nil || len(delta.Source.Changes) != 1 || delta.Source.Changes[0].Action != "set" {
		t.Fatal("上次被判为副本的文件可能有了独立内容")
	}
}
