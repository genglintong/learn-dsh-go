package learn

import "testing"

func Test52Winner(t *testing.T) {
	docs := []SkillSummary{{"price", "home", 400, true}, {"tax", "other", 100, true}, {"price", "project", 100, false}, {"price", "second", 100, true}}
	best, code := PickSkill(docs, "price")
	if best.From != "project" || code != "SKILL_NOT_MODEL_INVOCABLE" {
		t.Fatalf("不要退到别的来源，得到 %v %s", best, code)
	}
	t.Log(best.From, code)
	if best, code = PickSkill(docs[:2], "price"); best.From != "home" || code != "" {
		t.Fatal("移开高优先级文件后，才允许选中 home")
	}
	if _, code = PickSkill(docs, "absent"); code != "SKILL_NOT_FOUND" {
		t.Fatal("查无此名")
	}
}
