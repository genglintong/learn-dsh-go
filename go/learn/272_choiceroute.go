package learn

import "slices"

type MenuModel struct {
	Provider, ID string
	Efforts      []string
}

func ValidateChoice(menu []MenuModel, provider, id, effort string) bool {
	for _, row := range menu {
		if row.Provider != provider || row.ID != id {
			continue
		}
		return effort == "" || slices.Contains(row.Efforts, effort)
	}
	return false
}
