package learn

import (
	"strconv"
	"strings"
)

func ReadValue(line, preview string, failed bool) (int, string, bool) {
	if failed {
		return 0, "", false
	}
	value, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		return 0, preview, false
	}
	return value, preview, true
}
