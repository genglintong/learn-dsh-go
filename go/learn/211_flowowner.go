package learn

import "slices"

func AcceptFlow(methods []string, method string, running bool) string {
	if len(methods) == 0 {
		return "missing"
	}
	if method == "" {
		method = methods[0]
	}
	if !slices.Contains(methods, method) {
		return "unknown"
	}
	if running {
		return "busy"
	}
	return method
}
