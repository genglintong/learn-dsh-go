package learn

func AllowFormerTitle(same bool, old, current int) bool {
	if !same {
		return false
	}
	return old < current
}
