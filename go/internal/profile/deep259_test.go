package profile

import (
	"testing"
)

func TestDeep259Unique(t *testing.T) {
	group := Row{"id": "group", "group": true, "config": []Row{{"id": "duplicate"}, {"id": "paused", "disabled": true}}}
	got := unique([]Row{{"id": "duplicate"}, group, {"id": "duplicate"}, {"name": "untitled"}})
	if v, seen := got["duplicate"]; !seen || v != nil {
		t.Fatal("重名仍必须占用这个地址")
	}
	if got["paused"]["disabled"] != true || got["group"] == nil || len(got) != 3 {
		t.Fatal("唯一性的判断与是否启用分开")
	}
}
