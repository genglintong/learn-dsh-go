package learn

// live contains active descendants of every depth. The root is not a slot.
func CanActivate(live map[string]bool, target string, limit int) bool {
	if live[target] {
		return true
	}
	used := 0
	for _, active := range live {
		if active {
			used++
		}
	}
	return used < limit
}
