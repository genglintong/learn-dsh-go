package learn

import (
	"slices"
	"testing"
)

func Test443SelectGuides(t *testing.T) {
	for _, ex := range []struct {
		removed string
		want    []string
	}{
		{"", []string{"引用", "计划", "交付"}}, {"tool-schedule", []string{"引用", "交付"}}, {"schedule", []string{"引用", "交付"}}, {"deliverable-file-references", []string{"引用", "计划"}}, {"present", []string{"引用", "计划", "交付"}},
	} {
		if got := SelectGuides(map[string]bool{ex.removed: true}); !slices.Equal(got, ex.want) {
			t.Fatalf("关闭 %q 后 %v", ex.removed, got)
		}
	}
}
