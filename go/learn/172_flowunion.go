package learn

func SingleBranch(matches []bool) bool {
	hits := 0
	for _, match := range matches {
		if match {
			hits++
		}
	}
	return hits == 1
}
