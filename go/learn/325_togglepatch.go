package learn

func SwitchAction(inherited, hasOverride, onlySwitch, current, desired bool) string {
	if hasOverride && onlySwitch && inherited == desired {
		return "删开关"
	}
	if current == desired {
		return "保持"
	}
	if hasOverride {
		return "改字段"
	}
	return "添覆盖"
}
