package learn

import "slices"

func UsableInputs(protocol bool, inputs, outputs []string) []string {
	if !protocol || outputs != nil && !slices.Contains(outputs, "text") {
		return nil
	}
	if inputs == nil {
		return []string{"text"}
	}
	var result []string
	for _, name := range inputs {
		if (name == "text" || name == "image") && !slices.Contains(result, name) {
			result = append(result, name)
		}
	}
	return result
}
