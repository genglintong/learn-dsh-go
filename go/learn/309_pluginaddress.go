package learn

import "strings"

func PackageRequest(raw string) (string, string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", "", false
	}
	i := strings.IndexByte(value[1:], '@')
	if i < 0 {
		return value, "", true
	}
	name, version := value[:i+1], value[i+2:]
	return name, version, version != ""
}
