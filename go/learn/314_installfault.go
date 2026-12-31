package learn

import "strings"

func PackageFault(timeout, missing bool, log string) string {
	if timeout {
		return "timeout"
	}
	if missing {
		return "pnpm-missing"
	}
	if strings.Contains(log, "E404") {
		return "not-found"
	}
	if strings.Contains(log, "ENOTFOUND") {
		return "network"
	}
	return "unknown"
}
