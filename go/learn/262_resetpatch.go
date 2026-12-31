package learn

type ConfigLine struct {
	ID, Value        string
	Disabled, Insert bool
}

// Only Value is reset. Other meaningful changes survive.
func ClearOverride(id string, rows []ConfigLine) []ConfigLine {
	var kept []ConfigLine
	for _, row := range rows {
		if row.ID == id && !row.Insert {
			row.Value = ""
			if !row.Disabled {
				continue
			}
		}
		kept = append(kept, row)
	}
	return kept
}
