package learn

func FormLayers(fallback int, inherited, user *int) (base, value int, overridden bool) {
	base = fallback
	if inherited != nil {
		base = *inherited
	}
	value = base
	if user != nil {
		value = *user
		overridden = true
	}
	return
}
