package account

import (
	"testing"
	"time"
)

func TestDeep220End(t *testing.T) {
	start := time.Unix(200, 0)
	end := start.Add(2 * time.Second)
	for input, want := range map[float64]time.Duration{0: 0, .125: 125 * time.Millisecond, 3: 2 * time.Second, 1e30: 2 * time.Second} {
		if !loginDeadline(start, end, input).Equal(start.Add(want)) {
			t.Fatal("不能延长或溢出原有期限")
		}
	}
	if !loginDeadline(start.Add(4*time.Second), end, 1).Equal(end) {
		t.Fatal("过期后仍保留原时刻")
	}
}
