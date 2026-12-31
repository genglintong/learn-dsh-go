package learn

// groups are indexed by the original query, never by completion time.
func InterleaveLinks(groups [][]string, limit int) ([]string, bool) {
	ranks := 0
	for _, group := range groups {
		ranks = max(ranks, len(group))
	}
	var links []string
	seen := map[string]bool{}
	for rank := 0; rank < ranks; rank++ {
		for _, group := range groups {
			if rank >= len(group) {
				continue
			}
			link := group[rank]
			if seen[link] {
				continue
			}
			if len(links) == limit {
				return links, true
			}
			links = append(links, link)
			seen[link] = true
		}
	}
	return links, false
}
