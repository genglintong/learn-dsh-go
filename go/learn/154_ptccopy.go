package learn

func ScopeInputs(previous, declared []string) []string {
	hidden := map[string]bool{}
	for _, k := range declared {
		hidden[k] = true
	}
	var out []string
	for _, k := range previous {
		if !hidden[k] {
			out = append(out, k)
		}
	}
	return out
}
