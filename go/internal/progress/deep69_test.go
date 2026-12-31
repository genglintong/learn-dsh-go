package progress

import (
	"slices"
	"strings"
	"testing"
)

func TestDeep69Normalize(t *testing.T) {
	a, b := Item{"A", Active}, Item{"B", Active}
	original := []Item{{"\ufeff\u00a0A ", Active}, b}
	good, err := Normalize(original, true)
	if err != nil || !slices.Equal(good, []Item{a, b}) || original[0].Content == "A" {
		t.Fatalf("输入被修改或没有正确去空白")
	}
	if _, err := Normalize(original, false); err == nil {
		t.Error("串行模式接受两个进行中任务")
	}
	if got, err := Normalize([]Item{{"A", Pending}}, false); err != nil || len(got) != 1 {
		t.Error("允许零个进行中任务")
	}
	got, err := Normalize(nil, false)
	if err != nil || got == nil || len(got) != 0 {
		t.Error("主动清空需要 []")
	}
	for _, tc := range []struct {
		list []Item
		part string
	}{
		{[]Item{a, b, {"\tA\t", Completed}}, `todos[2].content duplicates "A"`},
		{[]Item{{"<改>", Active}, {" <改> ", Completed}}, `duplicates "<改>"`},
		{[]Item{a, {"\t", Active}}, "todos[1].content must"},
	} {
		items, err := Normalize(tc.list, false)
		if err == nil || !strings.Contains(err.Error(), tc.part) || items != nil {
			t.Errorf("错误顺序或结果不对 %v %v", items, err)
		} else {
			t.Log(err)
		}
	}
}
