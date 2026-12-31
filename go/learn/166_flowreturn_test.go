package learn

import (
	"testing"
)

func Test166Finish(t *testing.T) {
	for reason, want := range map[string]string{"completed": "42", "cancelled": "ABORTED", "error": "RUN_FAILED", "unknown": "RUN_FAILED"} {
		if got := FinishPlan(reason, "42"); got != want {
			t.Fatal(reason, got)
		}
	}
	if FinishPlan("completed", "") != "null" {
		t.Fatal("没有返回值")
	}
}
