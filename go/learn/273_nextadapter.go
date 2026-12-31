package learn

func StepChoice(active, waiting, chosen string, begin bool) (string, string) {
	if chosen != "" {
		waiting = chosen
	}
	if begin && waiting != "" {
		active = waiting
		waiting = ""
	}
	return active, waiting
}
