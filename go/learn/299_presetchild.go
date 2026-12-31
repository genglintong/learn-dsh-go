package learn

func InheritPreset(parent, latest int, child bool) int {
	if child {
		return parent
	}
	return latest
}
