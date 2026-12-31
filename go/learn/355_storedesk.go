package learn

func PluginCounter(actions []string) (selected, enabled, live bool) {
	selected, enabled, live = true, true, true
	for _, action := range actions {
		switch action {
		case "disable-plugin":
			enabled = false
		case "enable-plugin":
			enabled = true
		case "enable-bundle":
			selected = true
		case "disable-bundle":
			selected = false
		case "restart":
			live = selected && enabled
		}
	}
	return
}
