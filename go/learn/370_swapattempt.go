package learn

func AttemptSwaps(order []string, broken string) (started, restore []string) {
	var removed []string
	for _, id := range order {
		removed = append(removed, id)
		if id == broken {
			return started, removed
		}
		started = append(started, id)
	}
	return started, nil
}
