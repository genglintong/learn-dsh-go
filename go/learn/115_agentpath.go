package learn

// Both arguments have already passed their own name checks.
func NameBranch(parent, name string) string {
	if parent == "lead" || parent == "" {
		return name
	}
	return parent + "/" + name
}
