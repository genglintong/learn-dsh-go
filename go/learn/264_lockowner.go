package learn

import (
	"strconv"
	"strings"
)

func ExpiredOwner(record string, self int, exited func(int) bool) bool {
	raw, ok := strings.CutSuffix(record, "\n")
	if !ok || raw == "" {
		return false
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return false
		}
	}
	pid, err := strconv.ParseUint(raw, 10, 31)
	if err != nil || pid == 0 || int(pid) == self {
		return false
	}
	return exited(int(pid))
}
