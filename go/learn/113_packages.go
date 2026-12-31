package learn

import (
	"cmp"
	"slices"
)

type PluginID struct{ Name, Version string }
type PluginEntry struct {
	ID        PluginID
	Active    bool
	Directory string
}

func ActivePackages(entries []PluginEntry) []PluginID {
	var ids []PluginID
	seen := map[PluginID]bool{}
	for _, e := range entries {
		if !e.Active || e.ID.Name == "" || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		ids = append(ids, e.ID)
	}
	slices.SortFunc(ids, func(a, b PluginID) int {
		if order := cmp.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return cmp.Compare(a.Version, b.Version)
	})
	return ids
}
