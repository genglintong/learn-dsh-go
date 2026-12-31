package learn

import (
	"slices"
	"testing"
)

func Test183Remove(t *testing.T) {
	ids := []string{"A", "B", "C"}
	for _, status := range []string{"completed", "killed", "failed"} {
		if got := ForgetJob(ids, "B", status, true); !slices.Equal(got, []string{"A", "C"}) {
			t.Fatal(got)
		}
		if got := ForgetJob(ids, "B", status, false); !slices.Equal(got, ids) {
			t.Fatal(got)
		}
	}
	for _, status := range []string{"running", "stopping", "unknown"} {
		if got := ForgetJob(ids, "B", status, true); !slices.Equal(got, ids) {
			t.Fatal(got)
		}
	}
}
