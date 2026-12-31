package learn

import (
	"testing"
)

func Test388Status(t *testing.T) {
	if s, n := RunExit("七件", "completed"); s != "七件\n" || n != 0 {
		t.Error(s, n)
	}
	if s, n := RunExit("七", "max-tokens"); s != "七\n" || n != 1 {
		t.Error(s, n)
	}
	if s, n := RunExit("", ""); s != "\n" || n != 1 {
		t.Error(s, n)
	}
}
