package learn

import (
	"testing"
)

func Test200Cut(t *testing.T) {
	if got := BranchCut([]string{"item", "inherited", "resume", "sale", "inherited", "resume"}); got != 4 {
		t.Fatal("找到最靠后的继承标记", got)
	}
	if BranchCut([]string{"item", "resume"}) != 0 {
		t.Fatal("普通重开不增加继承长度")
	}
}
