package learn

import (
	"reflect"
	"testing"
)

func Test69ReplaceList(t *testing.T) {
	old := []Todo{{"keep", "completed"}}
	a, b := Todo{"read", "in_progress"}, Todo{"test", "in_progress"}
	for _, tc := range []struct {
		add      []Todo
		parallel bool
		want     []Todo
		ok       bool
	}{
		{[]Todo{{" read ", "in_progress"}, {"test", "pending"}}, false, []Todo{a, {"test", "pending"}}, true},
		{[]Todo{a, {" read ", "pending"}}, true, old, false},
		{[]Todo{a, {" ", "pending"}}, true, old, false},
		{[]Todo{a, b}, false, old, false}, {[]Todo{a, b}, true, []Todo{a, b}, true},
		{[]Todo{{"read", "pending"}}, false, []Todo{{"read", "pending"}}, true},
		{nil, false, []Todo{}, true},
	} {
		got, ok := ReplaceList(old, tc.add, tc.parallel)
		t.Logf("提交 %v 并行 %t → 生效 %t 清单 %#v", tc.add, tc.parallel, ok, got)
		if ok != tc.ok || !reflect.DeepEqual(got, tc.want) || old[0].Task != "keep" {
			t.Errorf("want %#v %t", tc.want, tc.ok)
		}
	}
}
