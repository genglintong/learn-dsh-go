package learn

import (
	"strings"
	"testing"
)

func Test310Pinned(t *testing.T) {
	a := strings.Repeat("a", 40)
	b := strings.Repeat("b", 40)
	x := PinnedSource("market/stock.git", a, "/fruit/")
	if x != "market/stock#fruit" || x != PinnedSource("market/stock", b, "fruit") {
		t.Fatal("同一仓库与子目录")
	}
	if x == PinnedSource("market/stock", b, "tools") {
		t.Fatal("子目录不同")
	}
	for _, v := range []string{"main", a[:8], strings.Repeat("z", 40)} {
		if PinnedSource("market", v, "") != "" {
			t.Fatal("不稳定的来源")
		}
	}
}
