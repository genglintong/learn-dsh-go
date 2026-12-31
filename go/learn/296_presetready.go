package learn

type PresetPlugin struct{ Name, Needs string }

func MountPasses(rows []PresetPlugin) ([]string, bool) {
	ready := map[string]bool{"": true}
	var mounted []string
	for len(rows) > 0 {
		var waiting []PresetPlugin
		for _, row := range rows {
			if !ready[row.Needs] {
				waiting = append(waiting, row)
				continue
			}
			ready[row.Name] = true
			mounted = append(mounted, row.Name)
		}
		if len(waiting) == len(rows) {
			return mounted, false
		}
		rows = waiting
	}
	return mounted, true
}
