package learn

func ApplyListing(remote, ceiling, oldPixels int, vision bool) (int, int) {
	limit := ceiling
	if remote > 0 {
		limit = min(remote, ceiling)
	}
	if !vision {
		oldPixels = 0
	}
	return limit, oldPixels
}
