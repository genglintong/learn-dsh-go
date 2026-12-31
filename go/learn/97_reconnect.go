package learn

// RetryDecision returns true only for a tool that was explicitly refused
// and still exists on the very next connection.
func RetryDecision(refused, resource, alreadyRetried, nextOffersTool, canceled bool) bool {
	if !refused || resource || alreadyRetried {
		return false
	}
	if canceled {
		return false
	}
	return nextOffersTool
}
