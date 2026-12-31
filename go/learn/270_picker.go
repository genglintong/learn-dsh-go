package learn

func PickerGroups(order []string, sizes map[string]int) ([]string, []string) {
	var visible, failures []string
	for _, id := range order {
		n, ok := sizes[id]
		switch {
		case !ok || n < 0:
			failures = append(failures, id)
		case n > 0:
			visible = append(visible, id)
		}
	}
	return visible, failures
}
