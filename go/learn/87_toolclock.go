package learn

// Times count milliseconds from dispatch. A negative cancel time means
// that no parent cancellation is scheduled. For tied timestamps this example considers the parent before the policy.
func DeadlineResult(policy bool, budget, done, cancel, cleanup int) (string, int) {
	result, at := "OK", done
	if cancel >= 0 && cancel < at {
		result, at = "ABORTED", cancel
	}
	if policy && budget > 0 && budget < at {
		result, at = "TOOL_TIMEOUT", budget
	}
	if result != "OK" {
		at += cleanup
	}
	return result, at
}
