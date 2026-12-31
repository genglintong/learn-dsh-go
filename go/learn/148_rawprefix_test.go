package learn

import (
	"slices"
	"testing"
)

func Test148Prefix(t *testing.T) {
	rows := []string{"start", "text", "end"}
	v := ExportPrefix(rows, 2)
	if !slices.Equal(v, rows[:2]) {
		t.Fatal(v)
	}
	v[0] = "change"
	if rows[0] != "start" || ExportPrefix(rows, 4) != nil || ExportPrefix(rows, -1) != nil {
		t.Fatal(rows)
	}
}
