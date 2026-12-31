package learn

type PluginLine struct {
	ID     string
	Insert bool
}

func RemoveOwned(id string, rows []PluginLine) ([]PluginLine, bool) {
	owned := false
	for _, row := range rows {
		if row.ID == id && row.Insert {
			owned = true
		}
	}
	if !owned {
		return rows, false
	}
	var remaining []PluginLine
	for _, row := range rows {
		if row.ID != id {
			remaining = append(remaining, row)
		}
	}
	return remaining, true
}
