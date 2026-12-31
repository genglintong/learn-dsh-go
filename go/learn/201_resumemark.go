package learn

func CreatedThrough(last, repairs int, endsWithMarker bool) int {
	after := last + repairs
	if repairs > 0 || !endsWithMarker {
		after++
	}
	return after
}
