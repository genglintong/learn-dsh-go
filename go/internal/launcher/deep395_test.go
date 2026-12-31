package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep395Optional(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "cordis.patch.yml")
	if b, e := readFile(file, true); b != nil || e != nil {
		t.Fatal("可选层缺席应跳过")
	}
	if _, e := readFile(file, false); !errors.Is(e, invalid) {
		t.Fatal("显式要求的层缺席应失败")
	}
	write := func(b []byte) {
		if e := os.WriteFile(file, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write([]byte("[]\n"))
	if b, e := readFile(file, true); e != nil || string(b) != "[]\n" {
		t.Error("存在的可选文件必须读取")
	}
	for _, data := range [][]byte{{0xff}, make([]byte, (4<<20)+1)} {
		write(data)
		if _, e := readFile(file, true); e == nil {
			t.Error("编码和长度问题不能当成没有这个文件")
		}
	}
	if _, e := readFile(root, true); e == nil {
		t.Error("目录不能作为文本层")
	}
	link := filepath.Join(root, "link.yml")
	write([]byte("[]"))
	if os.Symlink(file, link) == nil {
		if _, e := readFile(link, true); e == nil {
			t.Error("不跟随最终文件的符号链接")
		}
	}
}
