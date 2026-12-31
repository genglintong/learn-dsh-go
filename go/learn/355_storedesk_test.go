package learn

import (
	"testing"
)

func Test355Counter(t *testing.T) {
	check := func(want [3]bool, actions ...string) {
		selected, row, live := PluginCounter(actions)
		if [3]bool{selected, row, live} != want {
			t.Fatal(actions, want)
		}
	}
	check([3]bool{true, false, true}, "disable-plugin", "enable-bundle")
	check([3]bool{true, false, false}, "disable-plugin", "enable-bundle", "restart")
	check([3]bool{false, true, false}, "disable-bundle", "restart")
	check([3]bool{true, true, true}, "disable-plugin", "restart", "enable-plugin", "restart")
}
