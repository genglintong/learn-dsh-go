package learn

func WindowAndUpdate(route, model int, mode string) (int, bool) {
	window := route
	if model > 0 {
		window = model
	}
	inHistory := mode == "in-history"
	return window, inHistory
}
