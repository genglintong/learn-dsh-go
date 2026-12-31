package learn

// NeedsConfig 只回答 config 是否必须出现。显式给出后的内容校验属于下一步。
func NeedsConfig(required, group, disabled, expression bool) bool {
	if group {
		return true
	}
	if disabled || expression {
		return false
	}
	return required
}
