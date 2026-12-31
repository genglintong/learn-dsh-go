package learn

func MemberNumbers(valid []bool, limit int) []int {
	ids := make([]int, len(valid))
	started := 0
	for ticket, ok := range valid {
		if !ok || started >= limit {
			continue
		}
		started++
		ids[ticket] = started
	}
	return ids
}
