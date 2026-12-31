package learn

func PublicPresetRow(row map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"id", "name"} {
		if value, ok := row[key].(string); ok {
			out[key] = value
		}
	}
	if row["group"] == true {
		children, _ := row["config"].([]map[string]any)
		nested := make([]map[string]any, 0, len(children))
		for _, child := range children {
			nested = append(nested, PublicPresetRow(child))
		}
		out["group"], out["config"] = true, nested
	}
	return out
}
