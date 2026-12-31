package learn

func BranchCut(kinds []string) int {
	cut := 0
	for seq, kind := range kinds {
		if kind == "inherited" {
			cut = seq
		}
	}
	return cut
}
