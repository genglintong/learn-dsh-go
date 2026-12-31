package learn

import (
	"testing"
)

func Test252Boundary(t *testing.T) {
	for raw, want := range map[string]string{"": "MISSING_CREDENTIAL", "  ": "INVALID_CREDENTIAL", "two words": "INVALID_CREDENTIAL", "🍏": "INVALID_CREDENTIAL", "\n sample \t": "ready"} {
		if KeyDecision(raw) != want {
			t.Fatal("来源状态错误")
		}
	}
}
