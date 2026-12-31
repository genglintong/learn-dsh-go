package skills

import (
	"context"
	"os"
	"testing"
)

func TestDeep54PinnedLocator(t *testing.T) {
	cwd := t.TempDir()
	const file = "p.md"
	putTestSkill(t, cwd, file, "---\nname: price\ndescription: same\n---\nold")
	r := Registry{Config: Config{Local: &Local{Custom: []string{cwd}, Watch: false}, CacheLimit: 1}}
	snap, err := r.Snapshot(t.Context(), cwd)
	if err != nil {
		t.Fatal(err)
	}
	load := func(name string, model bool, body, code string) {
		t.Helper()
		got, errCode := r.Load(t.Context(), snap, name, model)
		if errCode != code || got.Body != body {
			t.Fatalf("name=%s model=%t 想要 %q %s，得到 %q %s", name, model, body, code, got.Body, errCode)
		}
		t.Log(name, model, got.Body, errCode)
	}
	putTestSkill(t, cwd, file, "---\nname: price\ndescription: same\n---\nfresh")
	load("price", true, "fresh", "")
	putTestSkill(t, cwd, file, "---\nname: price\ndescription: same\ndisable-model-invocation: yes\n---\nmanual")
	load("price", true, "", Forbidden)
	load("price", false, "manual", "")
	path := putTestSkill(t, cwd, file, "---\nname: tax\ndescription: same\nuser-invocable: false\n---\nother")
	load("price", true, "", Missing)
	snap, err = r.Snapshot(t.Context(), cwd)
	if err != nil {
		t.Fatal(err)
	}
	load("tax", true, "other", "")
	load("tax", false, "", Missing)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if d, _ := r.Load(ctx, snap, "tax", true); d.Body != "" {
		t.Fatal("取消后仍然注入正文")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	load("tax", true, "", Missing)
}
