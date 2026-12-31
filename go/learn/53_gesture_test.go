package learn

import (
	"slices"
	"testing"
)

func Test53GestureSources(t *testing.T) {
	batch := []SkillInput{
		{"hooks-claude-code", []string{"/build"}},
		{"user", []string{"check /price /price pre/report /tax.", "/go-test\n/PRICE /bad--name"}},
		{"agent-instructions", []string{"/deploy"}},
		{"user", []string{"/price\t/tax"}},
	}
	want := []string{"price", "go-test", "tax"}
	if got := GestureNames(batch); !slices.Equal(got, want) {
		t.Fatalf("要 %v，得到 %v", want, got)
	}
	if got := GestureNames(batch[1:2]); len(got) != 2 {
		t.Error("上一步的去重表不能挡住用户的新请求")
	}
	t.Log(want)
}
