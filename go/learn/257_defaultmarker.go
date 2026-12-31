package learn

func EffortAfterResume(old string, automatic, sameRoute bool, next string) string {
	if !sameRoute {
		return next
	}
	if automatic || old == "" {
		return next
	}
	return old
}
