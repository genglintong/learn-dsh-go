package learn

import (
	"golang.org/x/mod/semver"
	"slices"
)

func SortCandidates(current string, versions []string) []string {
	var out []string
	for _, v := range versions {
		if semver.IsValid(v) && semver.Compare(v, current) > 0 {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return semver.Compare(b, a) })
	return out
}
