package learn

import "testing"

func Test84Cursor(t *testing.T) {
	feed := []JobPiece{{false, "price"}, {true, "fee"}, {false, "end\n"}}
	first, n := ReadDelta(feed[:1], 0, "running")
	second, m := ReadDelta(feed[:1], n, "running")
	last, k := ReadDelta(feed, m, "completed, exit code: 3")
	if first != "price\n[status: running]" || n != 1 {
		t.Errorf("首次读取 %q，位置 %d", first, n)
	}
	if second != "(no new output)\n[status: running]" || m != 1 {
		t.Errorf("重复读取 %q，位置 %d", second, m)
	}
	if last != "end\n[stderr]\nfee\n[status: completed, exit code: 3]" || k != 3 {
		t.Errorf("新输出与终态 %q，位置 %d", last, k)
	}
}
