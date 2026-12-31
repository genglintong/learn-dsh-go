package learn

import (
	"testing"
)

func Test137Slash(t *testing.T) {
	for _, line := range []string{"", "/", "/ go", " /goal", "/Goal", "/目标", "/goal\u3000a", "/-a", "/1", "/goal!", "/a\u000bb"} {
		if _, _, ok := RawSlash(line); ok {
			t.Fatal(line)
		}
	}
	for _, tail := range []string{"", " \t42 ", "\nnext", "\r\n"} {
		if name, args, ok := RawSlash("/a-0_b" + tail); !ok || name != "a-0_b" || args != tail {
			t.Fatal(name, args, ok)
		}
	}
}
