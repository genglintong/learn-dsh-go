package learn

func CommitListing(generation, active int, incoming, previous string, ok bool) string {
	if generation != active {
		return previous
	}
	if !ok {
		return previous
	}
	return incoming
}
