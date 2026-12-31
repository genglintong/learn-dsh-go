package learn

import "slices"

func OfferIDs(authorized, listed bool, local, remote []string) []string {
	if !authorized {
		return []string{}
	}
	if listed {
		return slices.Clone(remote)
	}
	return slices.Clone(local)
}
