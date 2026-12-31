package learn

func RememberSample(old, seen, latest string, retained, compared bool, modified, at int) string {
	if retained {
		return old
	}
	if compared {
		return seen
	}
	if modified > at {
		return ""
	}
	return latest
}
