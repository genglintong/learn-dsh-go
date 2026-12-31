package learn

import "slices"

func ChooseBundle(list []string, name string, on, ready, protected bool) ([]string, bool) {
	selected := slices.Contains(list, name)
	if on && !ready || !on && selected && protected {
		return list, false
	}
	if selected == on {
		return list, true
	}
	next := slices.Clone(list)
	if on {
		return append(next, name), true
	}
	return slices.DeleteFunc(next, func(v string) bool { return v == name }), true
}
