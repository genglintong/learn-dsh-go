package learn

func RecordHealth(readable bool, records []bool) (int, bool) {
	if !readable {
		return 0, false
	}
	kept := 0
	for _, ok := range records {
		if ok {
			kept++
		}
	}
	return kept, kept == len(records)
}
