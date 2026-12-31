package learn

import "golang.org/x/mod/semver"

// ClientGate takes complete versions in the v-prefixed Go notation.
func ClientGate(known bool, now, minimum string) string {
	if minimum == "" {
		if known {
			return "允许"
		}
		return "不支持"
	}
	if !semver.IsValid(now) || !semver.IsValid(minimum) {
		return "不支持"
	}
	if semver.Compare(now, minimum) < 0 {
		return "请升级"
	}
	return "允许"
}
