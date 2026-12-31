package learn

import (
	"testing"
)

func Test136Outcome(t *testing.T) {
	if s, d := PowerOutput("A🍎Z", 2, 0, false); s != "A…" || d {
		t.Fatal(s, d)
	}
	if s, d := PowerOutput("A🍎Z", 3, 4, false); s != "A🍎… · failed" || d {
		t.Fatal(s, d)
	}
	if s, d := PowerOutput("ok", 2, 0, true); s != "ok · timeout" || !d {
		t.Fatal(s, d)
	}
	if s, d := PowerOutput("🍎", 2, 0, false); s != "🍎" || d {
		t.Fatal(s, d)
	}
}
