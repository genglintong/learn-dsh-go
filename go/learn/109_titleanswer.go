package learn

import "strings"

func AcceptCaption(local, finish, output string, hasTool bool) string {
	if finish != "stop" || hasTool {
		return local
	}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if len(line) > 4 && strings.HasPrefix(line, "**") && strings.HasSuffix(line, "**") {
			inner := line[2 : len(line)-2]
			if !strings.Contains(inner, "**") && strings.TrimSpace(inner) == inner {
				return inner
			}
		}
		return line
	}
	return local
}
