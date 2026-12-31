package learn

import "strconv"

type PresetRow struct {
	Name  string
	Group []PresetRow
}

func BrokenPresetRow(rows []PresetRow) string {
	for i, row := range rows {
		label := "row " + strconv.Itoa(i+1)
		if row.Name == "" {
			return label
		}
		if inner := BrokenPresetRow(row.Group); inner != "" {
			return label + " " + inner
		}
	}
	return ""
}
