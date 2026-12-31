package learn

// Cursor is an offset among visible matching rows, never a task ID.
// This exercise starts after validating cursor >= 0 and 1 <= limit <= 100.
func ReadyPage(rows []Ticket, cursor, limit int) (indices []int, next int) {
	matched := 0
	for i, row := range rows {
		if row.State != "pending" || row.Blocked {
			continue
		}
		if matched < cursor {
			matched++
			continue
		}
		if len(indices) == limit {
			return indices, matched
		}
		indices = append(indices, i+1)
		matched++
	}
	return indices, 0
}
