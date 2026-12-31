package exercise

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestProofExamples(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles independent versions of the reference package")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{4, 7, 20} {
		t.Run(fmt.Sprintf("%02d", id), func(t *testing.T) {
			var report bytes.Buffer
			for _, dir := range []string{"internal/exercise/testdata", "internal/exercise/testdata/solutions"} {
				want := 0
				if strings.HasSuffix(dir, "solutions") {
					want = 3
				}
				count, err := evaluate(t.Context(), root, dir, id, &report)
				if err != nil || count != want || ProofCount(id) != 3 {
					t.Fatalf("%s: found %d defects, want %d: %v\n%s", dir, count, want, err, report.String())
				}
			}
		})
	}
}

func TestMissingProofDoesNotCount(t *testing.T) {
	for _, bad := range []string{
		"", "failed to build",
		`{"Action":"pass"}`,
		`{"Action":"skip","Test":"TestProof04"}{"Action":"pass"}`,
		`{"Action":"output","Output":"panic: example"}{"Action":"pass","Test":"TestProof04"}{"Action":"pass"}`,
	} {
		if _, err := verdict(strings.NewReader(bad), "TestProof04", nil); err == nil {
			t.Fatal("invalid evidence accepted", bad)
		}
	}
}
