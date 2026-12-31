package learn

import (
	"slices"
	"testing"
)

func Test163History(t *testing.T) {
	rows := []ProgramEvent{{"tool/call", "p", "source"}, {"tool/ptc-dispatch-start", "p:ptc:1", "read"}, {"tool/ptc-dispatch", "p:ptc:1", "7"}, {"tool/result", "p:ptc:1", "other"}, {"tool/result", "p", "42"}, {"tool/result", "p", "duplicate"}}
	if got := ProgramHistory(rows); !slices.Equal(got, []string{"42"}) {
		t.Fatal(got)
	}
	if len(ProgramHistory(rows[:3])) != 0 {
		t.Fatal("premature")
	}
}
