package learn

import "encoding/json"

type DeskModel struct{ Provider, Model, Effort string }

func PickDeskModel(current DeskModel, models []string, value string) (DeskModel, bool) {
	choices := append(models[:len(models):len(models)], current.Model)
	for _, m := range choices {
		id, _ := json.Marshal([]string{current.Provider, m})
		if m != "" && string(id) == value {
			return DeskModel{Provider: current.Provider, Model: m}, true
		}
	}
	return current, false
}
