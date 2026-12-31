package learn

// A nil setting means absent. A negative tool setting delegates the limit to its provider.
func NextDepth(current int, shared, tool *int) (int, bool) {
	limit := 1
	if shared != nil {
		limit = *shared
	}
	if tool != nil {
		limit = *tool
	}
	next := current + 1
	return next, limit < 0 || next <= limit
}
