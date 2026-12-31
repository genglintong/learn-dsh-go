package projection

import (
	"testing"
)

func TestDeep198Replay(t *testing.T) {
	v := lesson(t)
	r := units()
	rows := v.Record.Rows
	rows["hidden"] = Row{1, 0, 1.0}
	next, snap, e := r.Restore(rows, v.Events[1:], 1, v.Header)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, snap, 3, map[string]any{"title": "checkout", "price": 8.0})
	if len(next) != 3 || next["hidden"] != (Row{1, 3, 4.0}) {
		t.Fatal("只推进已注册的三个单元")
	}
	if _, _, e = r.Restore(rows, v.Events[2:], 2, v.Header); e != ErrRewind {
		t.Fatal("标题缺少中间记录")
	}
	if _, _, e = r.Restore(nil, []Event{v.Events[0], v.Events[2]}, 0, v.Header); e != ErrGap {
		t.Fatal("不能跨过日志缺口")
	}
}
