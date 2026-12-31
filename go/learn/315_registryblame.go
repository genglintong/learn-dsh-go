package learn

import "strings"

func MirrorRetry(kind, host, log string) bool {
	if kind != "network" && kind != "timeout" {
		return false
	}
	for _, line := range strings.Split(log, "\n") {
		if host != "" && strings.Contains(line, "error") && strings.Contains(line, host) {
			return false
		}
	}
	return true
}
