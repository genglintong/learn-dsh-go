package learn

// Return the disk value, the live value, and the result of the attempted change.
func PublishChange(old, next, observed string, activated, restored bool) (string, string, string) {
	if activated {
		return next, next, "成功"
	}
	if observed != next {
		return observed, old, "保留外部修改"
	}
	if !restored {
		return old, old, "恢复需检查"
	}
	return old, old, "已回滚"
}
