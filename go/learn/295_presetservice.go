package learn

func AddService(local map[string]string, key, value string, isolated bool) bool {
	if !isolated || local == nil {
		return false
	}
	if _, exists := local[key]; exists {
		return false
	}
	local[key] = value
	return true
}
