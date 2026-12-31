package learn

func PlanTitle(name, description string, phases []string) int {
	if name == "" || description == "" {
		return -1
	}
	for i, title := range phases {
		if title == "" {
			return i + 1
		}
	}
	return 0
}
