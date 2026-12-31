package learn

type PaperForm struct{ Version, Score int }

func SaveForm(cached, disk PaperForm, expected *int, score int) (PaperForm, bool) {
	current := cached
	if disk != cached {
		current = disk
	}
	if expected != nil && current.Version != *expected {
		return current, false
	}
	if score != current.Score {
		current.Score = score
		current.Version++
	}
	return current, true
}
