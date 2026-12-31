package learn

import (
	"testing"
)

func Test97OnlyARefusalMayBeRetried(t *testing.T) {
	for bits := 0; bits < 32; bits++ {
		got := RetryDecision(bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0, bits&16 != 0)
		if got != (bits == 9) {
			t.Errorf("wrong decision at %05b", bits)
		}
	}
}
