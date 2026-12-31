package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func putTestSkill(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDeep52PickFirst(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	putTestSkill(t, cwd, ".git", "repo")
	putTestSkill(t, cwd, ".dsh/skills/first/SKILL.md", "---\nname: price\ndescription: high\ndisable-model-invocation: true\n---\nproject")
	putTestSkill(t, cwd, ".dsh/skills/second.md", "---\nname: price\ndescription: same\n---\nsecond")
	putTestSkill(t, home, "skills/p.md", "---\nname: price\ndescription: low\n---\nhome")
	putTestSkill(t, home, "skills/t.md", "---\nname: tax\ndescription: low\n---\nextra")
	r := Registry{Config: Config{Local: &Local{DefaultRoots: true, DSHHome: home}, DescriptionLimit: 500}}
	snapshot, err := r.Snapshot(t.Context(), cwd)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Complete || len(snapshot.selected) != 2 {
		t.Fatalf("应该选出两个名字，实际 %d", len(snapshot.selected))
	}
	price := snapshot.selected["price"]
	if price.Description != "high" || price.Model {
		t.Fatal("更宽松的副本越过了优先级")
	}
	if _, code := r.Load(t.Context(), snapshot, "price", true); code != Forbidden {
		t.Fatal("模型不应读到同名的任意副本")
	}
	if doc, code := r.Load(t.Context(), snapshot, "price", false); code != "" || doc.Body != "project" {
		t.Fatal("用户应当读到项目版本")
	}
	list := r.Catalog(snapshot, nil, false)
	if list == nil || len(list.Entries) != 1 || list.Entries[0].Name != "tax" {
		t.Fatal("过滤不应影响其他名字")
	}
	t.Log("4 份声明 → 2 个名字 → 模型只见 tax → /price 读取项目版本")
}
