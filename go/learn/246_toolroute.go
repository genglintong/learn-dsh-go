package learn

// ToolProjection follows one initially unavailable tool beside an active baseline.
func ToolProjection(mode string, changes []string) []string {
	var retained []string
	active := false
	for _, change := range changes {
		if change == "+" && !active {
			active = true
			if mode == "in-history" || mode == "addition-only" {
				retained = append(retained, change)
			}
		} else if change == "-" && active {
			active = false
			if mode == "in-history" {
				retained = append(retained, change)
			} else {
				retained = nil
			}
		}
	}
	return retained
}
