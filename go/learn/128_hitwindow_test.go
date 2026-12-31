package learn

import (
	"testing"
)

func Test128ByRune(t *testing.T) {
	for _, c := range []struct {
		at, width int
		want      string
	}{{0, 4, "青🍎红…"}, {3, 5, "…红绿蓝…"}, {5, 4, "…绿蓝紫"}, {3, 2, "…绿"}, {1, 1, "…"}, {1, 6, "青🍎红绿蓝紫"}} {
		if got := MarkedExcerpt("青🍎红绿蓝紫", c.at, c.width); got != c.want {
			t.Errorf("at %d width %d got %s", c.at, c.width, got)
		}
	}
}
