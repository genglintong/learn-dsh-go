package learn

import "slices"

func PublicEntry(native, program, engine bool, tools []string) []string {
	if native == program {
		return nil
	}
	if program {
		if !engine {
			return nil
		}
		return []string{"run_code"}
	}
	return slices.Clone(tools)
}
