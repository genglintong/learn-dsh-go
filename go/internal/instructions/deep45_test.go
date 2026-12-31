package instructions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeep45NestedRoots(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "ui")
	cwd := filepath.Join(child, "assets")
	if err := os.MkdirAll(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, ".git"), []byte("gitdir: example"), 0600); err != nil {
		t.Fatal(err)
	}
	found, err := findRoot(t.Context(), cwd, []string{".git"})
	if err != nil || found != child || !slices.Equal(Chain(found, cwd), []string{child, cwd}) {
		t.Fatal("最近的标记是一个普通文件，也要停下")
	}
	if found, err := findRoot(t.Context(), cwd, nil); err != nil || found != cwd {
		t.Fatal("找不到时只取当前目录")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := findRoot(ctx, cwd, []string{".git"}); !errors.Is(err, context.Canceled) {
		t.Fatal("取消后还在查父目录")
	}
	if Chain(cwd, root) != nil {
		t.Fatal("不能读到根之外")
	}
}
