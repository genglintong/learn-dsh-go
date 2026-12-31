package learn

import (
	"slices"
	"testing"
)

func Test86JournalIsNotAProcess(t *testing.T) {
	log := []JobFact{{"job/registered", "p7", "run"}, {"job/settled", "p7", "closed"}, {"agent/inbox/spliced", "note-1", "wait"}, {"user/message", "note-1", "price"}, {"user/message", "note-1", "price"}, {"job/registered", "p8", "run"}}
	for n := range len(log) + 1 {
		got, canControl := ReopenJobs(log[:n])
		var want []string
		if n >= 4 {
			want = []string{"price"}
		}
		if canControl || !slices.Equal(got, want) {
			t.Errorf("看完前 %d 条，应恢复 %q 且无控制权，得到 %q %t", n, want, got, canControl)
		}
	}
}
