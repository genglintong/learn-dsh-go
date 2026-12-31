package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep378Grant(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := func(name string) string { return filepath.Join(base, name) }
	for _, name := range []string{"shop", "docs", "docs-old"} {
		if err := os.Mkdir(dir(name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	a := Access{CWD: dir("shop"), Additional: []string{dir("docs")}}
	root, rel, ok := selectRoot(a, "../docs/order.txt")
	if !ok || root != dir("docs") || rel != "order.txt" {
		t.Fatal("只允许显式授权的目录")
	}
	for _, name := range []string{"../docs-old/order.txt", "node/../../docs/order.txt", dir("extra")} {
		if _, _, ok := selectRoot(a, name); ok {
			t.Error("目录边界失效")
		}
	}
	if _, _, ok := selectRoot(Access{CWD: a.CWD}, "../docs/order.txt"); ok {
		t.Error("缺少授权")
	}
	if err := os.Symlink(dir("docs"), dir("link")); err == nil {
		a.Additional = []string{dir("link")}
		if _, _, ok := selectRoot(a, "../link/order.txt"); ok {
			t.Error("链接不能当成物理目录授权")
		}
	}
}
