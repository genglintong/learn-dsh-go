package learn

import (
	"path/filepath"
	"testing"
)

func Test410AnchorLocal(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "work")
	for arg, want := range map[string]string{
		".": cwd, "..": root, "./a;b": filepath.Join(cwd, "a;b"),
		"file:../quote 1.tgz": "file:" + filepath.Join(root, "quote 1.tgz"),
		"link:./stock":        "link:" + filepath.Join(cwd, "stock"),
		"stock@2":             "stock@2", "--dir=../a": "--dir=../a", "file:tar": "file:tar",
		".hidden": ".hidden", ".../test": ".../test", "git:../stock": "git:../stock",
	} {
		if got := AnchorLocal(arg, cwd); got != want {
			t.Errorf("参数 %q 解析成 %q，应为 %q", arg, got, want)
		}
	}
}
