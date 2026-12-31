package headless

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDeep375ReadTask(t *testing.T) {
	direct := Options{Task: "stock"}
	if got, err := direct.ReadTask(nil); got != "stock" || err != nil {
		t.Error("命令有正文，不能读 stdin")
	}
	pipe := Options{Pipe: true}
	if v, e := pipe.ReadTask(strings.NewReader("\xff\n货架\n")); v != "�\n货架\n" || e != nil {
		t.Error("保留换行，修复非法 UTF-8")
	}
	for _, r := range []io.Reader{strings.NewReader(" \t"), iotest.ErrReader(io.ErrUnexpectedEOF)} {
		if _, e := pipe.ReadTask(r); e == nil {
			t.Error("读失败或无内容")
		}
	}
}
