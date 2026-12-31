package learn

import (
	"errors"
	"testing"
)

func Test394FinishSwap(t *testing.T) {
	denied, unavailable := errors.New("发布失败"), errors.New("恢复失败")
	for _, tc := range []struct {
		moved, busy            bool
		publish, restore       error
		wantChecks, wantWrites int
	}{
		{true, false, nil, nil, 0, 0}, {false, false, denied, nil, 0, 0}, {true, true, denied, nil, 1, 0},
		{true, false, denied, nil, 1, 1}, {true, false, denied, unavailable, 1, 1},
	} {
		checks, writes := 0, 0
		e := FinishSwap(tc.moved, tc.publish, func() bool { checks++; return tc.busy }, func() error { writes++; return tc.restore })
		if checks != tc.wantChecks || writes != tc.wantWrites {
			t.Errorf("探测 %d 次，恢复 %d 次，检查目标空缺与备份是否同时成立", checks, writes)
		}
		if !errors.Is(e, tc.publish) || tc.restore != nil && !errors.Is(e, tc.restore) {
			t.Error("恢复不能吃掉发布错误，双重失败应能各自查到")
		}
	}
}
