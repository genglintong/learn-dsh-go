package learn

import "testing"

func Test55CatalogProjection(t *testing.T) {
	list := SkillList{Rows: [][2]string{{"price", "total"}}}
	empty := SkillList{}
	pending := SkillList{Incomplete: true}
	for i, tc := range []struct {
		published bool
		visible   *SkillList
		next      SkillList
		want      string
	}{
		{false, nil, empty, "skip"}, {false, nil, list, "first"}, {true, &list, list, "skip"},
		{true, &list, empty, "replace"}, {true, &empty, empty, "skip"}, {true, nil, list, "replace"},
		{false, nil, pending, "first"}, {true, &pending, empty, "replace"}, {true, nil, empty, "replace"},
	} {
		if got := PublishSkills(tc.published, tc.visible, tc.next); got != tc.want {
			t.Errorf("第 %d 组想要 %s，得到 %s", i+1, tc.want, got)
		}
		t.Log(i+1, tc.want)
	}
}
