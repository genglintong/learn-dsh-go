package learn

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/iotest"
)

func Test28NoClobber(t *testing.T) {
	cwd := t.TempDir()
	root, err := os.OpenRoot(cwd)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	broken := io.MultiReader(strings.NewReader("half"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err = PublishNew(root, "answer", broken); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("源读取中断不能宣布成功", err)
	}
	if names, e := os.ReadDir(cwd); e != nil || len(names) != 0 {
		t.Fatal("半成品或草稿对外可见")
	}
	if err = PublishNew(root, "answer", strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	if err = PublishNew(root, "answer", strings.NewReader("second")); !errors.Is(err, fs.ErrExist) {
		t.Fatal("创建不能变成覆盖", err)
	}
	if data, e := root.ReadFile("answer"); e != nil || string(data) != "first" {
		t.Fatal("先完成者的内容丢失了")
	}
	if entries, e := os.ReadDir(cwd); e != nil || len(entries) != 1 {
		t.Fatal("完成后只应有目标文件")
	}
	if err = PublishNew(root, "another/name", strings.NewReader("x")); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("函数只收已打开目录下的文件名")
	}
}
