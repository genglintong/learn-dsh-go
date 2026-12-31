package learn

import "strings"

func BuildNames(line string) []string {
	_, tail, ok := strings.Cut(line, "Ignored build scripts: ")
	if !ok {
		return nil
	}
	var out []string
	for _, raw := range strings.Split(tail, ",") {
		name := strings.TrimSpace(raw)
		if name != "" && !strings.ContainsAny(name, "*?") {
			out = append(out, name)
		}
	}
	return out
}
