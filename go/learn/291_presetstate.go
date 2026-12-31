package learn

func PresetEnabled(parent string, disabled, condition bool) string {
	if parent == "关" || disabled {
		return "关"
	}
	if parent == "待定" || condition {
		return "待定"
	}
	return "开"
}
