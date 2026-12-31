package learn

func RecallBudget(packages, rows int) (int, int, int) {
	count := min(packages, 8)
	visible := min(rows, 12)
	omitted := packages - count
	return count, visible, omitted
}
