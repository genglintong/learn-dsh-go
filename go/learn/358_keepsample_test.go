package learn

import (
	"testing"
)

func Test358Sample(t *testing.T) {
	for _, c := range []struct {
		hold, read bool
		when       int
		want       string
	}{
		{true, true, 15, "v1"}, {false, true, 15, "v2"}, {false, false, 10, "v3"}, {false, false, 11, ""}, {true, false, 0, "v1"},
	} {
		if got := RememberSample("v1", "v2", "v3", c.hold, c.read, c.when, 10); got != c.want {
			t.Errorf("%+v got %q", c, got)
		}
	}
	if got := RememberSample("old", "", "new", false, true, 4, 10); got != "" {
		t.Error("比较时缺失也是一份记录")
	}
}
