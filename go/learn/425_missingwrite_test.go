package learn

import (
	"testing"
)

func Test425CallOffered(t *testing.T) {
	calls := 0
	read := &BoundAction{Run: func() string { calls++; return "12" }}
	write := &BoundAction{Run: func() string { calls++; return "changed" }}
	next := &BoundAction{Run: read.Run}
	offered := map[string]*BoundAction{"read": read}
	for _, tc := range []struct {
		name    string
		current map[string]*BoundAction
	}{
		{"write", map[string]*BoundAction{"write": write}},
		{"read", nil},
		{"read", map[string]*BoundAction{"read": next}},
	} {
		if text, ok := CallOffered(tc.name, offered, tc.current); ok || text != "UNKNOWN_TOOL" || calls != 0 {
			t.Fatal("未声明、撤下或已换实现的调用必须在执行前停止")
		}
	}
	value, ok := CallOffered("read", offered, offered)
	if !ok || value != "12" || calls != 1 {
		t.Fatal("同一步仍有效的 read 应调用一次并返回 12")
	}
}
