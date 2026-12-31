package learn

import "slices"

func NarrowPresetTools(host, wanted []string) []string {
	var visible []string
	for _, name := range host {
		if slices.Contains(wanted, name) {
			visible = append(visible, name)
		}
	}
	return visible
}
