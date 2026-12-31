package learn

// A normal missing or stale name still goes through policy. A permit
// cannot restore the entry that was already missing at preparation time.
func CheckTwice(current, policy func() bool, printOne func()) string {
	captured := current != nil && current()
	if policy != nil && !policy() {
		return "HOOK_DENIED"
	}
	if !captured || !current() || printOne == nil {
		return "UNKNOWN_TOOL"
	}
	printOne()
	return "printed"
}
