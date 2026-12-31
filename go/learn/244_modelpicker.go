package learn

type PickerModel struct {
	ID, Name string
	Limit    int
}

func PickerRows(signed bool, offered []PickerModel, fallback int) []PickerModel {
	if !signed {
		return nil
	}
	var rows []PickerModel
	for _, m := range offered {
		if m.Name == "" {
			m.Name = m.ID
		}
		if m.Limit == 0 {
			m.Limit = fallback
		}
		rows = append(rows, m)
	}
	return rows
}
