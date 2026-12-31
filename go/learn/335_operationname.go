package learn

import (
	"regexp"
	"strings"
)

func ReportedPackage(input string) string {
	name := strings.TrimSpace(input)
	if len(name) > 1 {
		if at := strings.IndexByte(name[1:], '@'); at >= 0 {
			name = name[:at+1]
		}
	}
	pattern := regexp.MustCompile("^(?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$")
	if !pattern.MatchString(name) {
		return ""
	}
	return name
}
