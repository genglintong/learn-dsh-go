package account

import (
	"testing"
)

func TestDeep219Active(t *testing.T) {
	for _, phase := range []string{"initializing", "waiting-browser", "exchanging", "committing"} {
		if !active(phase) {
			t.Fatal("仍在执行", phase)
		}
	}
	for _, phase := range []string{"", "expired", "succeeded", "cancelled", "failed"} {
		if active(phase) {
			t.Fatal("已经结束", phase)
		}
	}
}
