package learn

type ProfileEdit struct {
	Bundles, Patch string
	Manual, Failed bool
}

func RefreshDecisions(edits []ProfileEdit) []int {
	var runs []int
	var last [2]string
	valid := false
	for i, edit := range edits {
		stamp := [2]string{edit.Bundles, edit.Patch}
		if valid && !edit.Manual && last == stamp {
			continue
		}
		runs = append(runs, i)
		if !edit.Failed {
			last, valid = stamp, true
		}
	}
	return runs
}
