package learn

import (
	"regexp"
	"strconv"
)

func ReplyPort(raw string) int {
	rule := regexp.MustCompile("(?i)^http://(?:localhost|127[.]0[.]0[.]1|\\[::1\\]):([0-9]+)/?$")
	match := rule.FindStringSubmatch(raw)
	if match == nil {
		return 0
	}
	port, e := strconv.ParseUint(match[1], 10, 16)
	if e != nil {
		return 0
	}
	return int(port)
}
