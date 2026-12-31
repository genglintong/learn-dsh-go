package learn

import (
	"testing"
)

func Test255Disabled(t *testing.T) {
	for _, row := range []struct {
		disabled     bool
		picked, want string
	}{{true, "high", ""}, {true, "", "off"}, {true, "off", "off"}, {false, "", "high"}, {false, "low", "low"}, {false, "medium", ""}} {
		got, ok := ThinkingChoice(row.disabled, row.picked)
		if got != row.want || ok != (row.want != "") {
			t.Fatal("没有分清省略、关闭与冲突")
		}
	}
}
