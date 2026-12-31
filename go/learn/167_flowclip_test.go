package learn

import (
	"testing"
)

func Test167Preview(t *testing.T) {
	for _, c := range []struct {
		limit int
		want  string
		rest  int
	}{{0, "", 4}, {1, "价", 3}, {2, "价�", 2}, {3, "价🍐", 1}, {9, "价🍐7", 0}} {
		if got, n := PreviewJSON("价🍐7", c.limit); got != c.want || n != c.rest {
			t.Fatal(c, got, n)
		}
	}
}
