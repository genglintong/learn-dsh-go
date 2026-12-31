package learn

import "testing"

func Test56WriteOrReceipt(t *testing.T) {
	for _, tc := range []struct {
		path                string
		disk, receipt, want bool
	}{
		{"price.md", true, true, true}, {"price/SKILL.md", true, false, true},
		{"price.md", false, true, false}, {"price.md", false, false, false},
		{"../skills-old/price.md", true, true, false}, {"price/notes.md", true, true, false},
		{"price/docs/SKILL.md", true, true, false},
	} {
		w := SkillWrite{"/repo/skills", "/repo/skills/" + tc.path, tc.disk, tc.receipt}
		if got := RescanSkills(w); got != tc.want {
			t.Errorf("%+v 想要 %t，得到 %t", w, tc.want, got)
		}
		t.Log(tc.path, tc.disk, tc.receipt, tc.want)
	}
}
