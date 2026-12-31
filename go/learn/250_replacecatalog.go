package learn

import "slices"

func CatalogChoice(defaults, patch []string, provided bool) []string {
	if !provided {
		return slices.Clone(defaults)
	}
	return slices.Clone(patch)
}
