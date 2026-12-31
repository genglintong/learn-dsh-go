package learn

import "slices"

func ExportPrefix(rows []string, committed int) []string {
	if committed < 0 || committed > len(rows) {
		return nil
	}
	original := rows[:committed]
	return slices.Clone(original)
}
