package acp

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestDeep436Page(t *testing.T) {
	dir := t.TempDir()
	rows := []Header{{"c", dir, 20, ""}, {"a", dir, 20, ""}, {"d", dir, 19, ""}, {"open", dir, 50, ""}, {"b", dir, 20, ""}, {"child", dir, 60, "subagent"}, {"foreign", filepath.Join(dir, "branch"), 40, ""}}
	s := server{host: Host{Config: Config{PageSize: 2}, Headers: func() ([]Header, error) { return slices.Clone(rows), nil }}, live: map[string]*record{"open": {}}}
	p := Fields{"cwd": dir}
	for i, want := range [][]string{{"a", "b"}, {"c", "d"}} {
		page, err := s.list(p)
		if err != nil {
			t.Fatal(err)
		}
		items, ok := page["sessions"].([]Fields)
		if !ok || len(items) != 2 || items[0]["sessionId"] != want[0] || items[1]["sessionId"] != want[1] {
			t.Fatalf("第 %d 页错误 %v", i+1, page)
		}
		if i == 0 {
			if page["nextCursor"] != cursor(Header{Created: 20, ID: "b"}) {
				t.Fatal("游标必须指向实际显示的最后一条")
			}
			p["cursor"] = page["nextCursor"]
			rows = append(rows, Header{"new", dir, 70, ""})
		} else if _, exists := page["nextCursor"]; exists {
			t.Fatal("最后一页无下一项")
		}
	}
}
