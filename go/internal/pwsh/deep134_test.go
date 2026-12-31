package pwsh

import (
	"strings"
	"testing"
)

func TestDeep134Quote(t *testing.T) {
	body := "$x=\"a`b\"\r\nWrite-Output $x\x1b"
	if Quote(body) != "`$x=`\"a``b`\"`nWrite-Output `$x`e" {
		t.Fatal("expected one escape layer")
	}
	a, b := Markers("X")
	if line := Wrap(body, a, b); strings.ContainsAny(line, "\r\n\x1b") || !strings.Contains(line, a) || !strings.Contains(line, b) || !strings.Contains(line, Quote(body)) {
		t.Fatal("protocol must fit one input line with both delimiters")
	}
}
