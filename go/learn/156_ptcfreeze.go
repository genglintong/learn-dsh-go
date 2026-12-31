package learn

import "encoding/json"

func FreezeArgs(arg map[string]any) (map[string]any, bool) {
	data, err := json.Marshal(arg)
	if err != nil || arg == nil {
		return nil, false
	}
	var copy map[string]any
	if err := json.Unmarshal(data, &copy); err != nil {
		return nil, false
	}
	return copy, true
}
