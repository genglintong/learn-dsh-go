package learn

import (
	"slices"
	"testing"
)

func Test78RiskyWriters(t *testing.T) {
	other := []WorkArea{{"A", "in_progress", []string{"lib", "lib/main.go"}}, {"B", "pending", []string{"lib"}}, {"C", "in_progress", []string{"lib/ui"}}, {"D", "in_progress", []string{"test"}}}
	for _, c := range []struct {
		id, status, scope string
		want              []string
	}{
		{"X", "pending", "lib/price.go", []string{"A"}}, {"X", "pending", "library", nil}, {"X", "pending", "lib", []string{"A", "C"}},
		{"A", "in_progress", "lib/main.go", nil}, {"X", "completed", "lib", nil}, {"X", "in_progress", "lib/ui", []string{"A", "C"}},
	} {
		got := RiskyWriters(WorkArea{c.id, c.status, []string{c.scope}}, other)
		t.Logf("%s 写 %s，提醒 %v", c.id, c.scope, got)
		if !slices.Equal(got, c.want) {
			t.Errorf("期望 %v", c.want)
		}
	}
}
