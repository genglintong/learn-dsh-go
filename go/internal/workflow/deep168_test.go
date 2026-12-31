package workflow

import (
	"runtime"
	"testing"
)

func TestDeep168Slots(t *testing.T) {
	c := Default()
	want := min(16, max(1, runtime.GOMAXPROCS(0)-2))
	if c.Slots() != want {
		t.Fatal(c.Slots(), want)
	}
	c.Parallel = 24
	if c.Slots() != 24 {
		t.Fatal(c.Slots())
	}
}
