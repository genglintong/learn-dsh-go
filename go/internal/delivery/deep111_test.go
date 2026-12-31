package delivery

import "testing"

func TestDeep111Prefix(t *testing.T) {
	l := Log{start: 9}
	for i, v := range []string{"铅笔<&>", "笔", "七元"} {
		l.Observe("pen", 9+i, "test", nil, map[string]any{"seq": 9 + i, "text": v})
	}
	h := map[string]any{"version": 4, "id": "pen"}
	want := Batch{1, 4, h, 8, 10, l.pending[:2]}
	full := Encode(want)
	for _, delta := range []int{0, -1, 0} {
		b := l.Prefix(h, len(full)+delta)
		if b == nil || b.Through != 10+delta || len(b.Events) != 2+delta || b.After != 8 {
			t.Fatalf("字节变化 %d 时得到 %+v", delta, b)
		}
	}
	if l.Prefix(h, 1) != nil || len(l.pending) != 3 {
		t.Fatal("不能跳过或提前移除事件")
	}
	if got := string(Encode(map[string]string{"text": "<&>\u2028\\u003c"})); got != "{\"text\":\"<&>\u2028\\\\u003c\"}" {
		t.Fatalf("编码差异 %q", got)
	}
}
