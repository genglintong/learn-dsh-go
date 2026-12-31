package learn

// Mode is "on", "off" or empty. Legacy sessions could store a task
// before DSH had an explicit on/off setting.
type BoardFact struct {
	Mode     string
	TaskRoot string
}

// BoardChoice returns the effective mode and whether the root must persist
// an initial selection. Inherited examples can explain the past but do not
// configure this independent root.
func BoardChoice(root string, facts []BoardFact, inherited int, startup, defaultOn bool) (enabled, save bool) {
	selected := false
	for index, fact := range facts {
		if index < inherited {
			continue
		}
		switch fact.Mode {
		case "on", "off":
			enabled, selected = fact.Mode == "on", true
		default:
			if !selected && fact.TaskRoot == root {
				enabled, selected = true, true
			}
		}
	}
	if selected || !startup || !defaultOn {
		return enabled, false
	}
	return true, true
}
