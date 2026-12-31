package acp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep434Directory(t *testing.T) {
	root := t.TempDir()
	a, alias := filepath.Join(root, "shop"), filepath.Join(root, "alias")
	if err := os.Mkdir(a, 0700); err != nil {
		t.Fatal(err)
	}
	if SameDirectory(a, root) || SameDirectory("", "") || !SameDirectory(a, a) {
		t.Fatal("基础路径检查错误")
	}
	if !SameDirectory(alias, alias+string(filepath.Separator)+".") {
		t.Fatal("词法回退丢失了同一个入口")
	}
	if err := os.Symlink(a, alias); err != nil {
		t.Skip("此环境不允许创建目录链接")
	}
	if !SameDirectory(a, alias) {
		t.Fatal("同一物理目录被拒绝")
	}
	if err := os.Rename(a, filepath.Join(root, "new")); err != nil {
		t.Fatal(err)
	}
	if SameDirectory(a, alias) {
		t.Fatal("链接两端均已失效，不能继续信任旧映射")
	}
}
