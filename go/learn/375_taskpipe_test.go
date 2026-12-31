package learn

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func Test375Pipe(t *testing.T) {
	if got, ok := InputTask("库存", nil); !ok || got != "库存" {
		t.Error(got)
	}
	if got, ok := InputTask("-", strings.NewReader(" 查\n库存\n")); !ok || got != " 查\n库存\n" {
		t.Error(got)
	}
	if _, ok := InputTask("-", strings.NewReader(" \n")); ok {
		t.Error("空任务")
	}
	if _, ok := InputTask("-", iotest.ErrReader(io.ErrUnexpectedEOF)); ok {
		t.Error("读失败")
	}
}
