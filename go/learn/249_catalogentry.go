package learn

import "slices"

func CatalogInputs(values []string) ([]string, bool) {
	if values == nil {
		return []string{"text"}, true
	}
	if len(values) == 0 {
		return nil, false
	}
	out := []string{}
	for _, v := range values {
		if v != "text" && v != "image" || slices.Contains(out, v) {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}
