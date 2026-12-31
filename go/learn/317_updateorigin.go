package learn

import "strings"

func Replaceable(installed, protected bool, name, source string) bool {
	if !installed || protected {
		return false
	}
	version, ok := strings.CutPrefix(source, name+"@")
	return ok && version != "" && !strings.Contains(version, ":")
}
