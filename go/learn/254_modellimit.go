package learn

func OutputCap(picked, model, route int) (limit int, fromDefault bool) {
	if picked > 0 {
		return picked, false
	}
	if model > 0 {
		return model, true
	}
	return route, true
}
