package project

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func projectTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDeep28Publish(t *testing.T) {
	cwd := projectTempDir(t)
	a := Access{CWD: cwd}
	first, err := resolve(a, "pkg/main.go", true)
	if err != nil {
		t.Fatal(err)
	}
	defer first.root.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = first.publish(ctx, "no"); !errors.Is(err, context.Canceled) {
		t.Fatal("取消时不能开目录或写文件", err)
	}
	if _, err = os.Stat(filepath.Join(cwd, "pkg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("提前创建了目录")
	}
	if _, err = first.publish(t.Context(), "one"); err != nil {
		t.Fatal("新文件未发布", err)
	}
	if _, err = first.publish(t.Context(), "late"); !errors.Is(err, fs.ErrExist) {
		t.Fatal("同一份缺席记录不能覆盖新文件")
	}
	if err = os.Chmod(first.path, 0750); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(first.path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	second, err := resolve(a, first.path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer second.root.Close()
	current, err := second.publish(t.Context(), "two")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && current.Mode().Perm() != 0750 {
		t.Fatal("原执行位丢失")
	}
	previous := make([]byte, 3)
	if _, err = old.Read(previous); err != nil || string(previous) != "one" {
		t.Fatal("旧句柄应该读到完整的旧内容")
	}
	now, err := os.ReadFile(first.path)
	if err != nil || string(now) != "two" {
		t.Fatal("新句柄应读到完整的新内容")
	}
	if _, err = second.publish(t.Context(), "lost"); !errors.Is(err, fs.ErrExist) {
		t.Fatal("不能持旧版本发布第二次")
	}
	if files, err := os.ReadDir(filepath.Dir(first.path)); err != nil || len(files) != 1 {
		t.Fatal("留下未清理的临时文件")
	}
}
func TestProjectScope(t *testing.T) {
	cwd := projectTempDir(t)
	for _, name := range []string{"../other", filepath.Join(filepath.Dir(cwd), "other.txt"), "\x00", "x\ny"} {
		if _, ok := validatePath(cwd, name); ok {
			t.Fatal("路径未拒绝")
		}
	}
	if _, err := resolve(Access{CWD: cwd, ReadOnly: true}, "a", true); !errors.Is(err, fs.ErrPermission) {
		t.Fatal("只读模式")
	}
}
