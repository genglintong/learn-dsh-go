package learn

func FinishPlan(reason, value string) string {
	switch reason {
	case "cancelled":
		return "ABORTED"
	case "completed":
		if value == "" {
			return "null"
		}
		return value
	default:
		return "RUN_FAILED"
	}
}
