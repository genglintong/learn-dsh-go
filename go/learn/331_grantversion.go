package learn

import "slices"

func AdjustGrant(old []string, current, target string, on, accepted bool) ([]string, bool) {
	if on && (!accepted || target != current) {
		return old, false
	}
	next := slices.Clone(old)
	if !on {
		return slices.DeleteFunc(next, func(v string) bool { return v == target }), true
	}
	if !slices.Contains(next, target) {
		next = append(next, target)
	}
	return next, true
}
