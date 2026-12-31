package learn

type LookupResult struct {
	Index int
	Name  string
}

func DetailSlots(total, limit int, done []LookupResult) ([]string, int) {
	count := min(max(total, 0), max(limit, 0))
	entries := make([]string, count)
	for _, r := range done {
		if r.Index >= 0 && r.Index < count {
			entries[r.Index] = r.Name
		}
	}
	return entries, max(0, total-count)
}
