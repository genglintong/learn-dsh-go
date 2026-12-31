package delivery

import "testing"

func TestDeep112Observe(t *testing.T) {
	var l Log
	for i := 0; i < 6; i++ {
		l.Observe("pen", i, "text", nil, i)
	}
	for i, a := range []Receipt{{"pen", 4, 3}, {"pen", 4, 1}, {"fork", 4, 5}, {"pen", 3, 5}, {"pen", 4, 8}} {
		l.Observe("pen", 6+i, Accepted, Encode(a), a)
		want := 4
		if i == 4 {
			want = 9
		}
		if l.broken || l.start != want || len(l.pending) != 7+i-want {
			t.Fatalf("回执 %d 后待发起点 %d，长度 %d", i, l.start, len(l.pending))
		}
	}
	l.Observe("pen", 11, Accepted, Encode(Receipt{"pen", 4, 11}), "invalid")
	if !l.broken || l.Prefix(map[string]any{}, 999) != nil {
		t.Fatal("未来确认位置不能放行")
	}
	var gap Log
	gap.Observe("pen", 1, "text", nil, 1)
	if !gap.broken {
		t.Fatal("事件缺口未阻止上传")
	}
}
