package preset

import (
	"testing"
)

func TestDeep300Projection(t *testing.T) {
	now := "store"
	for _, e := range []Event{{"note", Fields{"agentPreset": "other"}}, {Selected, Fields{"agentPreset": "gift"}}, {Selected, Fields{"agentPreset": 42}}} {
		now = Project(now, e)
	}
	same(t, now, "gift")
}
