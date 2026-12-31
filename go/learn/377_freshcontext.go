package learn

type RunContext struct{ Directory, Sandbox, Approval, Identity string }

func NeedReminder(before, now RunContext) bool {
	if before.Directory != now.Directory {
		return true
	}
	if before.Sandbox != now.Sandbox || before.Approval != now.Approval {
		return true
	}
	return before.Identity != now.Identity
}
