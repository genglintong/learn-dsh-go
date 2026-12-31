package learn

type PatchLine struct {
	ID     string
	Insert bool
}

func ForeignRows(lines []PatchLine) []string {
	known := map[string]bool{}
	for _, line := range lines {
		if line.Insert {
			known[line.ID] = true
		}
	}
	var foreign []string
	for _, line := range lines {
		if line.Insert || known[line.ID] {
			continue
		}
		foreign = append(foreign, line.ID)
		known[line.ID] = true
	}
	return foreign
}
