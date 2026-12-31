package learn

// The output is data. The caller does not get an evaluator.
func ReadSetting(tag, text string) (string, bool, bool) {
	switch tag {
	case "", "!!str":
		return text, false, true
	case "!!js":
		return text, true, true
	default:
		return "", false, false
	}
}
