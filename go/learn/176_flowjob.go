package learn

func ClaimJob(owner string, live []string, limit int) bool {
	used := 0
	for _, id := range live {
		if id == owner {
			used++
		}
	}
	return used < limit
}
