package pwsh

import (
	"testing"
)

func TestDeep135Footer(t *testing.T) {
	start, end := Markers("X")
	echo := Wrap("$x=7", start, end) + "\n"
	if _, ok := Footer(echo, end); ok {
		t.Fatal("accepted typed marker")
	}
	for _, s := range []string{"", "0", "-1\n", " 1\n", "2x\n", "4294967296\n"} {
		if _, ok := Footer(echo+end+s, end); ok {
			t.Fatal("invalid status", s)
		}
	}
	for _, s := range []string{"123\n", "123   \r\n", "123\ndsh> "} {
		if n, ok := Footer(echo+end+s, end); !ok || n != 123 {
			t.Fatal("lost exit status", n, ok)
		}
	}
}
