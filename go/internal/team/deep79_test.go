package team

import "testing"

func TestDeep79FilterPage(t *testing.T) {
	b := New("desk", 6)
	b.tasks = []Task{{ID: "A", Status: Running, OwnerID: "session-x", OwnerName: "price"}, {ID: "B", Status: Pending}, {ID: "C", Status: Deleted}, {ID: "D", Status: Pending}, {ID: "E", Status: Pending}}
	resolve := func(key string) (Actor, bool) { return Actor{"session-x", "price"}, key == "price" }
	page, err := b.list(map[string]any{"ready": true, "limit": float64(2)}, resolve)
	if err != nil || len(page.Tasks) != 2 || page.Tasks[0].ID != "B" || page.Tasks[1].ID != "D" || page.Next != 2 {
		t.Fatal("前两张应是 B、D，下一页从 2 开始")
	}
	last, err := b.list(map[string]any{"ready": true, "cursor": float64(page.Next)}, resolve)
	if err != nil || len(last.Tasks) != 1 || last.Tasks[0].ID != "E" || last.Next != 0 {
		t.Fatal("尾页只含 E")
	}
	own, err := b.list(map[string]any{"owner": "price"}, resolve)
	if err != nil || len(own.Tasks) != 1 || own.Tasks[0].Owner != "price" || own.Tasks[0].OwnerID != "" {
		t.Fatal("按会话筛选，对外展示名字")
	}
	if _, err = b.list(map[string]any{"owner": "price", "unowned": false}, resolve); err == nil {
		t.Fatal("false 也算提供了过滤条件")
	}
	t.Logf("B D → %d → E", page.Next)
}
