package learn

func DeviceStep(exists, valid bool) string {
	if !exists {
		return "create"
	}
	if !valid {
		return "stop"
	}
	return "reuse"
}
