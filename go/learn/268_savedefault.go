package learn

func CopySelection(next map[string]string) (map[string]string, bool) {
	if next["provider"] == "" || next["model"] == "" {
		return nil, false
	}
	out := map[string]string{"provider": next["provider"], "model": next["model"]}
	if value, present := next["reasoningEffort"]; present {
		if value == "" {
			return nil, false
		}
		out["reasoningEffort"] = value
	}
	return out, true
}
