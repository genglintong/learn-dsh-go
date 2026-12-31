package learn

type AutoPolicy struct {
	Owner int
	Auto  bool
}

func PagePolicy(current AutoPolicy, owner int, remove, auto bool) AutoPolicy {
	if remove {
		if owner == current.Owner {
			return AutoPolicy{Auto: true}
		}
		return current
	}
	if current.Owner != 0 {
		return current
	}
	return AutoPolicy{Owner: owner, Auto: auto}
}
