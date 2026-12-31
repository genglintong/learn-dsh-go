package learn

import "slices"

func ResetField(current []string, index int, array bool, inherited *string) []string {
	out := slices.Clone(current)
	if index < 0 || index >= len(out) {
		return out
	}
	if array || inherited == nil {
		return slices.Delete(out, index, index+1)
	}
	out[index] = *inherited
	return out
}
