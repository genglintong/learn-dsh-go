package learn

// stale marks a stored revision that no longer matches the persisted source.
func IndexLocation(live, disk, stored, stale bool) (table string, drop bool) {
	drop = stored && (!disk || !live && stale)
	switch {
	case live:
		return "resident", drop
	case !disk:
		return "none", drop
	case !stored || stale:
		return "insert", drop
	default:
		return "reuse", false
	}
}
