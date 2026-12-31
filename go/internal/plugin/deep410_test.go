package plugin

import (
	"path/filepath"
	"testing"
)

func TestDeep410LocalArg(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "work")
	for arg, want := range map[string]string{
		".": cwd, "..": root, "./with space": filepath.Join(cwd, "with space"),
		"file:../price.tgz": "file:" + filepath.Join(root, "price.tgz"),
		"link:./a;b":        "link:" + filepath.Join(cwd, "a;b"),
		".env.ini":          ".env.ini", "../x/../y": filepath.Join(root, "y"), "file:quote": "file:quote",
		"--output=./test": "--output=./test", "@shop/stock@1": "@shop/stock@1",
	} {
		if got := anchorPathSpec(arg, cwd); got != want {
			t.Errorf("参数 %q 没有按调用目录解释，或改动了非路径参数", arg)
		}
	}
}
