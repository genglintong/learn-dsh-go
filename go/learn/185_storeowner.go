package learn

func ClaimDomain(reserved map[string]bool, name string, load func() error) bool {
	if reserved[name] {
		return false
	}
	reserved[name] = true
	if load() != nil {
		delete(reserved, name)
		return false
	}
	return true
}
