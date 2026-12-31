package learn

import (
	"slices"
	"testing"
)

func Test323Foreign(t *testing.T) {
	lines := []PatchLine{{"stock", false}, {"fruit", true}, {"stock", false}, {"fruit", false}, {"stock", true}, {"price", false}, {"price", false}}
	if !slices.Equal(ForeignRows(lines), []string{"price"}) {
		t.Fatal("先查全部声明，再按行号找出仅覆盖的行")
	}
}
