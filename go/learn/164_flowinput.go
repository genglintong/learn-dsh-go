package learn

func WorkflowFields(in map[string]any) bool {
	if _, ok := in["script"].(string); !ok {
		return false
	}
	meta, ok := in["meta"].(map[string]any)
	if !ok {
		return false
	}
	for _, key := range []string{"name", "description"} {
		if _, ok := meta[key].(string); !ok {
			return false
		}
	}
	return true
}
