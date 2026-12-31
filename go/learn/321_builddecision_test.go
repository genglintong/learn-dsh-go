package learn

import (
	"maps"
	"testing"
)

func Test321Approve(t *testing.T) {
	before := map[string]string{"apple": "待定", "box": "拒绝"}
	got, ok := ApprovePending(before, []string{"apple", "box"})
	if ok || !maps.Equal(got, before) || before["apple"] != "待定" {
		t.Fatal("一项过期整批不写")
	}
	got, ok = ApprovePending(before, []string{"apple"})
	if !ok || got["apple"] != "同意" || before["apple"] != "待定" {
		t.Fatal("只改指定项")
	}
}
