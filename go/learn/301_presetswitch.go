package learn

func CanSwitchPreset(started, sameVersion, saved bool) string {
	if started {
		return "锁定"
	}
	if sameVersion && saved {
		return "跳过"
	}
	return "写入"
}
