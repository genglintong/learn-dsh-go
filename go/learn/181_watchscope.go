package learn

func WatchVisible(viewer, owner string, all bool) bool {
	if all {
		return true
	}
	if owner == "" {
		return true
	}
	return owner == viewer
}
