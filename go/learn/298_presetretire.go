package learn

func CollectPreset(retired bool, refs int, registered bool) bool {
	if !retired {
		return false
	}
	if refs > 0 {
		return false
	}
	return registered
}
