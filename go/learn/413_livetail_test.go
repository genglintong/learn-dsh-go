package learn

import (
	"bytes"
	"io"
	"testing"
)

type shortTerminal struct{}

func (shortTerminal) Write([]byte) (int, error) { return 0, nil }

func Test413ObserveProcess(t *testing.T) {
	var log bytes.Buffer
	original := []byte("ABC")
	next, err := ObserveProcess(original, []byte("DE"), 4, &log)
	if err != nil || string(next) != "BCDE" || log.String() != "DE" {
		t.Error("只转发本次新增的 DE，内部保留 BCDE")
	}
	data := []byte("响响END")
	next, err = ObserveProcess(next, data, 3, &log)
	if err != nil || string(next) != "END" || log.String() != "DE响响END" {
		t.Error("单块超过上限仍须完整输出")
	}
	data[len(data)-1] = '!'
	if string(next) != "END" || string(original) != "ABC" {
		t.Error("缓冲与输入不能共用会变的底层数组")
	}
	next, err = ObserveProcess(next, []byte("x"), 0, shortTerminal{})
	if err != io.ErrShortWrite || len(next) != 0 {
		t.Error("即使不保留尾部，也不能吞掉写入失败")
	}
	if got, err := ObserveProcess(nil, []byte("A"), 2, nil); string(got) != "A" || err != nil {
		t.Error("后台预查只需缓冲")
	}
}
