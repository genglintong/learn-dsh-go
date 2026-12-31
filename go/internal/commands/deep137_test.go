package commands

import (
	"testing"
)

func TestDeep137Raw(t *testing.T) {
	for _, line := range []string{"", "/", " /goal", "/goal\u3000a", "/A", "/9", "/a.b", "/目标"} {
		if _, _, ok := Parse(line); ok {
			t.Fatal(line)
		}
	}
	for _, args := range []string{"", "\t42 ", "\r\n", " \u3000two"} {
		name, raw, ok := Parse("/x-1_b" + args)
		if !ok || name != "x-1_b" || raw != args {
			t.Fatal(name, raw, ok)
		}
	}
}
