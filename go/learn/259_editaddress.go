package learn

// EditAddresses keeps loader order, excluding every ambiguous occurrence.
func EditAddresses(ids []string) []string {
	counts := map[string]int{}
	for _, id := range ids {
		counts[id]++
	}
	var valid []string
	for _, id := range ids {
		if id != "" && counts[id] == 1 {
			valid = append(valid, id)
		}
	}
	return valid
}
