// Package civiltime canonicalizes time zones shared by SDK messages and schedules.
package civiltime

import (
	_ "embed"
	"regexp"
	"strings"
	_ "time/tzdata"
)

//go:embed zones.txt
var data string

var zoneName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+.-]*(/[A-Za-z0-9_+.-]+)+$`)

var exactNames, foldedNames = func() (map[string]string, map[string]string) {
	exact, folded := make(map[string]string), make(map[string]string)
	for line := range strings.SplitSeq(data, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, canonical, alias := strings.Cut(line, "\t")
		if !alias {
			canonical = name
		}
		exact[name] = canonical
		folded[strings.ToLower(name)] = canonical
	}
	return exact, folded
}()

func wireZone(name string) bool {
	return name == "UTC" || zoneName.MatchString(name)
}

func Canonical(name string) string {
	if wireZone(name) {
		if canonical := foldedNames[strings.ToLower(name)]; wireZone(canonical) {
			return canonical
		}
	}
	return ""
}

// System also accepts aliases such as GMT found in a process environment.
func System(name string) string {
	if canonical := exactNames[name]; wireZone(canonical) {
		return canonical
	}
	return ""
}
