package learn

// ApprovalAction 把语法、策略和写入结果分开。exact 由精确版本校验提供。
// save(true) 授权，save(false) 撤销。只有持久化成功才能给出成功回执。
func ApprovalAction(action string, v VersionArgs, current string, exact bool, save func(bool) error) (string, bool) {
	allow := action == "allow-version"
	if !exact || !allow && action != "revoke-version" {
		return "", false
	}
	if allow && (!v.Risk || v.Runtime != current) || !allow && v.Risk {
		return "", false
	}
	if err := save(allow); err != nil {
		return "", false
	}
	if allow {
		return "allowed", true
	}
	return "revoked", true
}
