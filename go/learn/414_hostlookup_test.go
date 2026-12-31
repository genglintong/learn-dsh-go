package learn

import (
	"slices"
	"testing"
)

func Test414HostSources(t *testing.T) {
	roots := []string{"host", "store", "shop"}
	for _, tc := range []struct {
		manifests map[string]bool
		first     string
		enabled   bool
		visits    int
	}{
		{map[string]bool{"host": false, "shop": true}, "host", false, 1},
		{map[string]bool{"store": true, "shop": true}, "store", true, 2},
		{map[string]bool{"shop": true}, "shop", true, 3},
		{nil, "", false, 3},
	} {
		var calls []string
		name, enabled := HostSources(roots, func(root string) (bool, bool) {
			calls = append(calls, root)
			value, found := tc.manifests[root]
			return found, value
		})
		if name != tc.first || enabled != tc.enabled || !slices.Equal(calls, roots[:tc.visits]) {
			t.Errorf("查找次序 %v，命中 %q，有补丁 %t", calls, name, enabled)
		}
	}
}
