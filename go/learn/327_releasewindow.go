package learn

import "golang.org/x/mod/semver"

func InVersionWindow(current, low, high string) bool {
	if !semver.IsValid(current) || !semver.IsValid(low) || !semver.IsValid(high) {
		return false
	}
	above := semver.Compare(current, low) >= 0
	below := semver.Compare(current, high) < 0
	return above && below
}
