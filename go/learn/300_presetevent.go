package learn

type PresetEvent struct{ Kind, ID string }

func FoldPreset(header string, events []PresetEvent) string {
	current := header
	for _, e := range events {
		if e.Kind == "selected" {
			current = e.ID
		}
	}
	return current
}
