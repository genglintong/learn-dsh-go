package learn

import "strings"

// caller and target are resolved names from a single tree.
func MayStop(caller, target string) bool {
	if target == "" || target == "lead" || caller == target {
		return false
	}
	if caller == "lead" {
		return true
	}
	return strings.HasPrefix(target, caller+"/")
}
