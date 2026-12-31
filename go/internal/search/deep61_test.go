package search

import (
	"reflect"
	"testing"
)

func TestDeep61WholeGroups(t *testing.T) {
	files := Group([]Match{{"a.go", Line{1, "<a>"}}, {"b.go", Line{2, "&"}}, {"a.go", Line{3, "中"}}})
	full := map[string]any{"shape": "matches", "files": files, "total": 3, "truncated": false}
	for _, tc := range []struct {
		limit, n int
		cut      bool
	}{
		{1, 1, true}, {jsonSize(full) - 2, 1, true}, {jsonSize(full) - 1, 2, true}, {jsonSize(full), 2, false},
	} {
		meta := metadata("matches", "files", files, false, 3, tc.limit)
		t.Logf("预算 %d，实际 %d → %+v", tc.limit, jsonSize(meta), meta)
		if meta["truncated"] != tc.cut || meta["total"] != 3 || meta["shape"] != "matches" || !reflect.DeepEqual(meta["files"], files[:tc.n]) {
			t.Error("分组、上限或计数错误")
		}
	}
	small := metadata("paths", "paths", []string{"a", "b"}, true, 101, 500)
	if small["total"] != 101 || small["truncated"] != true {
		t.Error("丢失正文原有的截断标记")
	}
	if jsonSize("<\u2028>") != 7 || jsonSize(`\u2028`) != 9 {
		t.Error("JSON 实际字节数错误")
	}
}
