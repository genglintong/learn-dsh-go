package learn

func KeepOrdinary(raw, edited map[string]string, live map[string]bool) map[string]string {
	out := map[string]string{}
	for k, v := range raw {
		if !live[k] {
			out[k] = v
		}
	}
	for k, v := range edited {
		if live[k] {
			out[k] = v
		}
	}
	return out
}
