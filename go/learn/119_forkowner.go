package learn

// "inherit" means an end-seed marker with data.inherited=true.
func BranchIdentity(rows []string) int {
	owner := -1
	for i, kind := range rows {
		if kind != "descriptor" {
			continue
		}
		if i > 0 && (i < 2 || rows[i-2] != "end" || rows[i-1] != "inherit") {
			return -1
		}
		owner = i
	}
	return owner
}
