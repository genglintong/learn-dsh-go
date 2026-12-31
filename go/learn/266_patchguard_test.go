package learn

import (
	"testing"
)

func Test266Guard(t *testing.T) {
	for _, tc := range []struct {
		effect, now, want string
		ok                bool
	}{
		{"new", "old", "new", true}, {"home", "old", "old", false}, {"new", "other", "other", false}, {"home", "other", "other", false},
	} {
		got, ok := CheckedEdit("old", "new", tc.effect, tc.now)
		if got != tc.want || ok != tc.ok {
			t.Fatal("需要检查外层覆盖和当前文件")
		}
	}
}
