package learn

import "testing"

func Test445WatchDeskClock(t *testing.T) {
	stream := []DeskFact{{"start", 10}, {"user", 11}, {"clock", 12}, {"answer", 16}, {"result", 18}, {"header", 19}}
	all := WatchDeskClock(DeskClock{}, stream)
	if all != (DeskClock{18, 12, 12}) {
		t.Fatalf("投影错误 %+v", all)
	}
	for i := range stream {
		prefix := WatchDeskClock(DeskClock{}, stream[:i])
		if restarted := WatchDeskClock(prefix, stream[i:]); restarted != all {
			t.Fatalf("第 %d 项恢复后状态不同", i)
		}
	}
	if got := WatchDeskClock(all, []DeskFact{{"end", 20}, {"start", 21}}); got != (DeskClock{18, 12, 0}) {
		t.Fatalf("换轮状态 %+v", got)
	}
}
