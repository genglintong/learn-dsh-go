package learn

import (
	"testing"
)

func Test162Keep(t *testing.T) {
	for _, reason := range []string{"ok", "exception", "quota"} {
		if !KeepProgram(true, reason) || KeepProgram(false, reason) {
			t.Fatal(reason)
		}
	}
	for _, reason := range []string{"timeout", "cancel", "crash", "unknown"} {
		if KeepProgram(true, reason) {
			t.Fatal(reason)
		}
	}
}
