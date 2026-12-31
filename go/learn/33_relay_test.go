package learn

import (
	"errors"
	"slices"
	"testing"
)

func Test33Receipt(t *testing.T) {
	for _, fail := range []bool{true, false} {
		in := RelayInbox{Pending: []string{"a"}}
		disk := []string{"a"}
		full := errors.New("disk full")
		wakes := 0
		err := in.EnqueueRelay("b", func(start int, id string) error {
			if start != 1 || id != "b" || len(in.Pending) != 1 {
				t.Error("落盘前的偏移量应取自旧收件箱")
			}
			if fail {
				return full
			}
			disk = append(disk, id)
			return nil
		}, func() {
			wakes++
			if len(disk) != 2 || !slices.Equal(in.Pending, disk) {
				t.Error("唤醒时两份数据都要有 b")
			}
		})
		if fail && (!errors.Is(err, full) || wakes != 0 || len(in.Pending) != 1) {
			t.Error("写盘失败不能改变收件箱或唤醒等待者")
		}
		if !fail && (err != nil || wakes != 1 || !slices.Equal(disk, []string{"a", "b"})) {
			t.Error("成功后恰好唤醒一次")
		}
	}
}
