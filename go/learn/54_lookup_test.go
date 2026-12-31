package learn

import "testing"

func Test54PolicyChange(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		model, now           bool
		body, code           string
		reads, invalidations int
	}{
		{"price", true, true, "new", "", 1, 0},
		{"price", false, true, "", "SKILL_NOT_MODEL_INVOCABLE", 0, 0},
		{"price", true, false, "", "SKILL_NOT_MODEL_INVOCABLE", 1, 0},
		{"sum", true, true, "", "SKILL_NOT_FOUND", 1, 1},
	} {
		reads, forgot := 0, 0
		index := SkillSummary{"price", "p.md", 100, tc.model}
		body, code := LookupSkill(index, func(path string) (SkillFile, bool) {
			if path != "p.md" {
				t.Fatal("读取了未中选的位置")
			}
			reads++
			return SkillFile{tc.name, "new", tc.now}, true
		}, func(path string) {
			if path != "p.md" {
				t.Fatal("失效对象错误")
			}
			forgot++
		})
		if body != tc.body || code != tc.code || reads != tc.reads || forgot != tc.invalidations {
			t.Errorf("新名称 %s，正文 %q，错误 %q，读取 %d，失效 %d", tc.name, body, code, reads, forgot)
		}
		t.Log(tc.name, body, code, reads, forgot)
	}
}
