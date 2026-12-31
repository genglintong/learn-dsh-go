package learn

import (
	"slices"
	"testing"
)

func Test316Versions(t *testing.T) {
	versions := []string{"old", "v1.0.0", "v1.1.0-rc.2", "v1.1.0", "v1.1.0-rc.11", "v1.0.0+more"}
	got := SortCandidates("v1.0.0", versions)
	if !slices.Equal(got, []string{"v1.1.0", "v1.1.0-rc.11", "v1.1.0-rc.2"}) {
		t.Fatal("按语义版本比较和排序", got)
	}
	if versions[0] != "old" {
		t.Fatal("不要改动输入")
	}
}
